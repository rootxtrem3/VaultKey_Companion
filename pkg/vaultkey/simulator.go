package vaultkey

import "context"

// SimulatorCredentialDetail is returned only by the explicit host simulator.
// Physical protocol-v1 devices never expose these fields.
type SimulatorCredentialDetail struct {
	ID        uint32 `json:"entry_id"`
	Service   string `json:"service"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	URL       string `json:"url"`
	Notes     string `json:"notes"`
	CreatedAt int64  `json:"created_at"`
}

// SimulatorTOTPDetail is returned only by the explicit host simulator.
// Secret and Code contain temporary test data, never physical-device data.
type SimulatorTOTPDetail struct {
	ID        uint32 `json:"entry_id"`
	Issuer    string `json:"issuer"`
	Account   string `json:"account"`
	Secret    string `json:"secret"`
	Algorithm string `json:"algorithm"`
	Digits    uint8  `json:"digits"`
	Period    uint16 `json:"period"`
	CreatedAt int64  `json:"created_at"`
	Code      string `json:"code"`
	Remaining uint16 `json:"remaining"`
	Unix      int64  `json:"unix"`
}

// SimulatorCredential reads a temporary test credential from the host
// simulator. Calling it against physical firmware fails with unknown_command.
func (c *Client) SimulatorCredential(
	ctx context.Context,
	id uint32,
) (SimulatorCredentialDetail, error) {
	if id == 0 {
		return SimulatorCredentialDetail{}, &RequestError{Message: "entry ID must be positive"}
	}
	raw, err := c.Do(ctx, "SIM_GET_CREDENTIAL", map[string]any{"entry_id": id}, false)
	return decodeResponse[SimulatorCredentialDetail](raw, err)
}

// SimulatorTOTP reads temporary test TOTP material and a device-generated code
// from the host simulator. Physical firmware does not implement this command.
func (c *Client) SimulatorTOTP(
	ctx context.Context,
	id uint32,
) (SimulatorTOTPDetail, error) {
	if id == 0 {
		return SimulatorTOTPDetail{}, &RequestError{Message: "entry ID must be positive"}
	}
	raw, err := c.Do(ctx, "SIM_GET_TOTP", map[string]any{"entry_id": id}, false)
	return decodeResponse[SimulatorTOTPDetail](raw, err)
}

// SimulatorCredential delegates to the connected client.
func (s *Session) SimulatorCredential(
	ctx context.Context,
	id uint32,
) (SimulatorCredentialDetail, error) {
	return s.client.SimulatorCredential(ctx, id)
}

// SimulatorTOTP delegates to the connected client.
func (s *Session) SimulatorTOTP(
	ctx context.Context,
	id uint32,
) (SimulatorTOTPDetail, error) {
	return s.client.SimulatorTOTP(ctx, id)
}
