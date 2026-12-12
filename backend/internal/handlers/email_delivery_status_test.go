package handlers

import "testing"

func TestEmailDeliveryStatus(t *testing.T) {
	cases := []struct {
		count emailDeliveryCounts
		want  string
	}{
		{emailDeliveryCounts{}, "unknown"},
		{emailDeliveryCounts{Total: 2}, "sending"},
		{emailDeliveryCounts{Total: 2, Sent: 2}, "sent"},
		{emailDeliveryCounts{Total: 2, Failed: 2}, "failed"},
		{emailDeliveryCounts{Total: 2, Sent: 1, Failed: 1}, "partial"},
	}
	for _, test := range cases {
		if got := emailDeliveryStatus(test.count); got != test.want {
			t.Errorf("status for %+v = %q, want %q", test.count, got, test.want)
		}
	}
}
