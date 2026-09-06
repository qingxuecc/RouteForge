package domain

type CAKEDiffserv string

const (
	CAKEBestEffort CAKEDiffserv = "besteffort"
	CAKEDiffserv3  CAKEDiffserv = "diffserv3"
	CAKEDiffserv4  CAKEDiffserv = "diffserv4"
	CAKEDiffserv8  CAKEDiffserv = "diffserv8"
)

func (value CAKEDiffserv) Valid() bool {
	return value == CAKEBestEffort || value == CAKEDiffserv3 || value == CAKEDiffserv4 || value == CAKEDiffserv8
}

type QoSClass struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	DSCP      string `json:"dscp,omitempty"`
	SegmentID string `json:"segmentId,omitempty"`
	HostCIDR  string `json:"hostCidr,omitempty"`
}

type QoSPolicy struct {
	ID             string       `json:"id"`
	Name           string       `json:"name"`
	UplinkID       string       `json:"uplinkId"`
	UploadKbit     int          `json:"uploadKbit"`
	DownloadKbit   int          `json:"downloadKbit"`
	Diffserv       CAKEDiffserv `json:"diffserv"`
	RTTMillis      int          `json:"rttMillis"`
	LinkOverhead   int          `json:"linkOverhead"`
	NAT            bool         `json:"nat"`
	ACKFilter      bool         `json:"ackFilter"`
	Classification []QoSClass   `json:"classification,omitempty"`
	Enabled        bool         `json:"enabled"`
}
