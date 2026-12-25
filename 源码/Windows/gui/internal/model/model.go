package model

import "encoding/json"

// Config 对应 zerolstun_config.jsonc。
type Config struct {
	Mode               string `json:"mode"`
	Method             string `json:"method"`
	TargetIP           string `json:"target_ip"`
	TargetPort         string `json:"target_port"`
	CustomGame         string `json:"custom_game"`
	BindIP             string `json:"bind_ip"`
	BindPort           string `json:"bind_port"`
	Stun               string `json:"stun"`
	Keepalive          string `json:"keepalive"`
	Interval           string `json:"interval"`
	UDP                bool   `json:"udp"`
	UPnP               bool   `json:"upnp"`
	QuitOnChange       bool   `json:"quit_on_change"`
	Retry              bool   `json:"retry"`
	Verbose            bool   `json:"verbose"`
	NotifyKind         string `json:"notify_kind"`
	NotifyURL          string `json:"notify_url"`
	NotifyChat         string `json:"notify_chat"`
	NotifyMailFrom     string `json:"notify_mail_from"`
	NotifyMailCode     string `json:"notify_mail_code"`
	NotifyMailTo       string `json:"notify_mail_to"`
	NotifyMailDisabled string `json:"notify_mail_disabled"`
	NotifyMailNotes    string `json:"notify_mail_notes"`
	NotifyMailProfiles string `json:"notify_mail_profiles"`
	NotifyBrandName    string `json:"notify_brand_name"`
	NotifyBrandIcon    string `json:"notify_brand_icon"`
	NotifyNote         string `json:"notify_note"`
	Domain             string `json:"domain"`
	SRVDomain          string `json:"srv_domain"`
	SRVService         string `json:"srv_service"`
	SRVProto           string `json:"srv_proto"`
	SRVEnable          bool   `json:"srv_enable"`
	SRVToken           string `json:"srv_token"`
	SRVPort            string `json:"srv_port"`
	WebNotifyEnable    bool   `json:"web_notify_enable"`
	WebNotifyAutoMode  bool   `json:"web_notify_auto_mode"`
	WebNotifyURL       string `json:"web_notify_url"`
	WebNotifySecret    string `json:"web_notify_secret_file"`
	WebNotifyGame      string `json:"web_notify_game"`
	WebNotifyVersion   string `json:"web_notify_version"`
	WebNotifyMax       string `json:"web_notify_players_max"`
	BindPortAck        string `json:"bind_port_ack,omitempty"`
	Schema             int    `json:"schema,omitempty"`

	Extra map[string]json.RawMessage `json:"-"`
}

type RttPoint struct {
	T int64   `json:"t"`
	V float64 `json:"v"`
}

type AddrPair struct {
	Port   int    `json:"port"`
	Local  string `json:"local"`
	Public string `json:"public"`
	Proto  string `json:"proto"`
}

type Player struct {
	Key      string     `json:"key"`
	Inst     int        `json:"inst"`
	IP       string     `json:"ip"`
	Port     int        `json:"port"`
	Proto    string     `json:"proto"`
	Region   string     `json:"region"`
	Rtt      *float64   `json:"rtt"`
	JoinedAt int64      `json:"joinedAt"`
	LastSeen int64      `json:"lastSeen"`
	History  []RttPoint `json:"history"`
	Quality  string     `json:"quality"`
	Direct   bool       `json:"direct"`
}

type LogLine struct {
	ID    int64  `json:"id"`
	T     int64  `json:"t"`
	Port  *int   `json:"port"`
	Level string `json:"level"`
	Text  string `json:"text"`
}

type IoStats struct {
	Conns int     `json:"conns"`
	UDP   int     `json:"udp"`
	Down  float64 `json:"down"`
	Up    float64 `json:"up"`
}

type BlacklistEntry struct {
	IP        string `json:"ip"`
	AddedAt   int64  `json:"addedAt"`
	ExpiresAt *int64 `json:"expiresAt"`
}

type NatProbe struct {
	Server string `json:"server"`
	Result string `json:"result"`
	Ok     bool   `json:"ok"`
}

type NatReport struct {
	Running bool       `json:"running"`
	Done    bool       `json:"done"`
	Verdict *string    `json:"verdict"`
	Title   string     `json:"title"`
	Detail  string     `json:"detail"`
	Probes  []NatProbe `json:"probes"`
	At      *int64     `json:"at,omitempty"`
}

type DomainStatus struct {
	Host        string `json:"host"`
	State       string `json:"state"`
	Resolved    string `json:"resolved"`
	Message     string `json:"message"`
	SRVHost     string `json:"srv_host"`
	SRVResolved string `json:"srv_resolved"`
	SRVState    string `json:"srv_state"`
}

type Instance struct {
	Port      int    `json:"port"`
	Alive     bool   `json:"alive"`
	ExitCode  *int   `json:"exitCode"`
	StartedAt *int64 `json:"startedAt"`
}

type Recipient struct {
	Email   string `json:"email"`
	Enabled bool   `json:"enabled"`
	Note    string `json:"note"`
}

type EngineSnapshot struct {
	RunState  string           `json:"runState"`
	Instances []Instance       `json:"instances"`
	Addrs     []AddrPair       `json:"addrs"`
	Players   []Player         `json:"players"`
	Logs      []LogLine        `json:"logs"`
	IO        IoStats          `json:"io"`
	StartedAt *int64           `json:"startedAt"`
	Blacklist []BlacklistEntry `json:"blacklist"`
}

type WebNotifyStatus struct {
	Enabled       bool   `json:"enabled"`
	Configured    bool   `json:"configured"`
	AutoMode      bool   `json:"autoMode"`
	State         string `json:"state"`
	AutoState     string `json:"autoState"`
	Manual        bool   `json:"manual"`
	Note          string `json:"note"`
	PlayersOnline int    `json:"playersOnline"`
	PlayersMax    int    `json:"playersMax"`
	LastOK        bool   `json:"lastOk"`
	LastError     string `json:"lastError"`
	LastAt        int64  `json:"lastAt"`
}

type Snapshot struct {
	EngineSnapshot
	Config        Config            `json:"config"`
	Recipients    []Recipient       `json:"recipients"`
	Domain        DomainStatus      `json:"domain"`
	Nat           NatReport         `json:"nat"`
	Version       string            `json:"version"`
	Kernel        string            `json:"kernel"`
	KernelVersion string            `json:"kernelVersion"`
	LocalIPs      []string          `json:"localIps"`
	Paths         map[string]string `json:"paths"`
	WebNotify     WebNotifyStatus   `json:"webNotify"`
}
