package jobinvitations

type CreateJobInvitationRequest struct {
	TalentPoolEntryID *uint  `json:"talent_pool_entry_id,omitempty"`
	CleanerID         uint   `json:"cleaner_id"`
	Message           string `json:"message"`
}
