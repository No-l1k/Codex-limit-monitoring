package wire

// Only these fields may leave a device. Times are UTC Unix milliseconds.
type Tokens struct {
	Input  int64 `json:"input_tokens"`
	Cached int64 `json:"cached_input_tokens"`
	Output int64 `json:"output_tokens"`
}

func (t Tokens) Volume() int64 { return t.Input + t.Output }
func (t Tokens) Valid() bool {
	return t.Input >= t.Cached && t.Cached >= 0 && t.Output >= 0 && t.Input < 1<<50 && t.Output < 1<<50
}

type Reading struct {
	Used float64
	End  int64
}
type Event struct {
	ID, Session, Model, Project string
	At                          int64
	Tokens
	Reading *Reading
	Gap     bool
}

func (t Tokens) Minus(u Tokens) Tokens {
	return Tokens{t.Input - u.Input, t.Cached - u.Cached, t.Output - u.Output}
}

type Repair struct {
	ID            string
	At            int64
	Before, After Tokens
}
type Recovery struct {
	ReviewHistory        bool
	Device               int
	From, Until, Expires int64
	Request              string
}
type Packet struct {
	Unverified     int      `json:",omitempty"`
	AvailableFrom  int64    `json:",omitempty"`
	RecoveryID     string   `json:",omitempty"`
	CounterVersion int      `json:",omitempty"`
	Repairs        []Repair `json:",omitempty"`
	Tag, Issue     string
	Events         []Event
}
type Enrollment struct{ Key, Salt string }
