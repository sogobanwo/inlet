package entity

// ServiceStatus says which parts of Inlet are keeping up.
type ServiceStatus struct {
	Deposits bool `json:"deposits"`
	Proofs   bool `json:"proofs"`
	Emails   bool `json:"emails"`
}
