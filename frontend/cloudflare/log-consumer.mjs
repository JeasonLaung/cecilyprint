// Queue credentials live on this consumer only, never in the browser bundle.
export default {
  async queue(batch, env) {
    const origin = new URL(env.BACKEND_ORIGIN);
    if (origin.protocol !== 'https:' || origin.username || origin.password || origin.pathname !== '/' || origin.search || origin.hash) {
      throw new Error('Configure BACKEND_ORIGIN as a backend HTTPS origin without credentials or a path');
    }
    const endpoint = new URL('/api/ingest/edge-access', origin);
    const sourceID = Number(env.EDGE_LOG_SOURCE_ID);
    const sourceName = (env.EDGE_LOG_SOURCE_NAME ?? 'cloudflare-cmclothes').trim();
    const useLegacyID = env.EDGE_LOG_SOURCE_ID !== undefined && env.EDGE_LOG_SOURCE_ID !== '';
    if ((useLegacyID ? !Number.isSafeInteger(sourceID) || sourceID < 1 : !sourceName || new TextEncoder().encode(sourceName).length > 64) || !env.EDGE_LOG_TOKEN || env.EDGE_LOG_TOKEN.length < 32) {
      throw new Error('Configure BACKEND_ORIGIN, a valid source name or ID, and EDGE_LOG_TOKEN');
    }
    const source = useLegacyID ? { source_id: sourceID } : { source_name: sourceName };
    async function deliver(messages) {
      return fetch(endpoint, {
        method: 'POST', redirect: 'manual',
        headers: { Authorization: `Bearer ${env.EDGE_LOG_TOKEN}`, 'Content-Type': 'application/json' },
        body: JSON.stringify({ ...source, events: messages.map(message => message.body) }),
        signal: AbortSignal.timeout(15000),
      });
    }
    async function committed(response) {
      if (!response.ok) {
        await response.body?.cancel();
        throw new Error(`Edge ingestion failed: HTTP ${response.status}`);
      }
      const result = await response.json();
      if (result.code !== 0) throw new Error('Edge ingestion rejected the batch');
    }
    const response = await deliver(batch.messages);
    if ([400, 413].includes(response.status)) {
      await response.body?.cancel();
      // Isolate malformed messages: healthy messages must not share their DLQ fate.
      for (const message of batch.messages) {
        try {
          await committed(await deliver([message]));
          message.ack();
        } catch (error) {
          console.error('edge_access_message_retry', JSON.stringify({ id: message.id, attempts: message.attempts, reason: error.message }));
          message.retry();
        }
      }
      return;
    }
    // Never acknowledge until the backend commits. A timeout after commit is
    // safe because event IDs remain stable across queue redelivery.
    await committed(response);
    batch.ackAll();
  },
};
