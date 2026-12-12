import { allowsExternalMedia } from './privacy';

interface YouTubePlayer {
  pauseVideo(): void;
  getPlayerState(): number;
}
interface PlayerEvent { target:YouTubePlayer; data?:number }
interface YouTubeAPI {
  Player:new(frame:HTMLIFrameElement,options:{events:{onReady:(event:PlayerEvent)=>void;onStateChange:(event:PlayerEvent)=>void}})=>YouTubePlayer;
}
type PlayerWindow=Window & {YT?:YouTubeAPI;onYouTubeIframeAPIReady?:()=>void};
let apiRequest:Promise<YouTubeAPI>|undefined;

function loadYouTubeAPI():Promise<YouTubeAPI> {
  const host=window as PlayerWindow;
  if(host.YT?.Player)return Promise.resolve(host.YT);
  if(!apiRequest)apiRequest=new Promise((resolve,reject)=>{
    const previous=host.onYouTubeIframeAPIReady;
    const timeout=window.setTimeout(()=>reject(new Error('YouTube player API timed out')),15000);
    host.onYouTubeIframeAPIReady=()=>{
      window.clearTimeout(timeout);
      if(host.YT?.Player)resolve(host.YT);
      previous?.();
    };
    if(!document.querySelector('script[src="https://www.youtube.com/iframe_api"]')){
      const script=document.createElement('script');
      script.src='https://www.youtube.com/iframe_api';
      script.addEventListener('error',()=>{
        window.clearTimeout(timeout);
        reject(new Error('YouTube player API unavailable'));
      },{once:true});
      document.head.append(script);
    }
  });
  return apiRequest;
}

function youtubeURL(frame:HTMLIFrameElement):URL|null {
  try{
    const url=new URL(frame.dataset.gallerySrc||'');
    const host=url.hostname.replace(/^www\./,'');
    return ['youtube.com','youtube-nocookie.com'].includes(host)&&url.pathname.startsWith('/embed/')?url:null;
  }catch{return null;}
}

export function createGalleryPlayback(root:ParentNode=document) {
  const videos=Array.from(root.querySelectorAll<HTMLVideoElement>('[data-media-gallery] video'));
  const players=new Map<HTMLIFrameElement,{player?:YouTubePlayer;ready:boolean}>();

  function pauseOthers(active:HTMLVideoElement|HTMLIFrameElement){
    videos.forEach(video=>{if(video!==active)video.pause();});
    players.forEach((entry,frame)=>{if(frame!==active&&entry.ready)entry.player?.pauseVideo();});
  }
  videos.forEach(video=>video.addEventListener('play',()=>pauseOthers(video)));

  function activateFrame(frame:HTMLIFrameElement){
    if(!allowsExternalMedia()){
      frame.removeAttribute('src');
      players.delete(frame);
      return;
    }
    const url=youtubeURL(frame);
    if(!url){if(!frame.hasAttribute('src'))frame.src=frame.dataset.gallerySrc!;return;}
    if(players.has(frame))return;
    url.searchParams.set('enablejsapi','1');
    url.searchParams.set('origin',window.location.origin);
    url.searchParams.set('playsinline','1');
    frame.src=url.href;
    const entry:{player?:YouTubePlayer;ready:boolean}={ready:false};
    players.set(frame,entry);
    void loadYouTubeAPI().then(api=>{
      if(!frame.isConnected)return;
      entry.player=new api.Player(frame,{events:{
        onReady(event){
          entry.player=event.target;
          entry.ready=true;
          if(frame.closest<HTMLElement>('[data-gallery-panel]')?.hidden){event.target.pauseVideo();return;}
          if(event.target.getPlayerState()===1)pauseOthers(frame);
        },
        onStateChange(event){
          if(event.data!==1)return;
          if(frame.closest<HTMLElement>('[data-gallery-panel]')?.hidden){event.target.pauseVideo();return;}
          pauseOthers(frame);
        },
      }});
    }).catch(error=>console.warn('Gallery playback coordination unavailable:',error));
  }

  function deactivateFrame(frame:HTMLIFrameElement){
    if(!allowsExternalMedia()){
      frame.removeAttribute('src');
      players.delete(frame);
      return;
    }
    const entry=players.get(frame);
    if(entry){if(entry.ready)entry.player?.pauseVideo();}
    else frame.removeAttribute('src');
  }
  return {activateFrame,deactivateFrame};
}
