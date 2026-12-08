package authcodeapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/companieshouse/chs.go/log"
)

const (
	companyAuthcodePath = "/private/company-authcode-api/company/%s/authcode"
	onBehalfOfHeader    = "X-On-Behalf-Of-User-Id"
)

// ErrNotFound is returned when company-authcode-api has no active authcode or cannot find the officer
var ErrNotFound = errors.New("company-authcode-api returned not found")

// CompanyAuthcodeClient calls company-authcode-api, which owns the authcode data and sends the letters
type CompanyAuthcodeClient struct {
	BaseURL string
	APIKey  string
}

// NewCompanyAuthcodeClient constructs a client for company-authcode-api
func NewCompanyAuthcodeClient(baseURL, apiKey string) *CompanyAuthcodeClient {
	return &CompanyAuthcodeClient{BaseURL: baseURL, APIKey: apiKey}
}

// CreateAuthcode creates a generated authcode for the company. It returns false, with no error, if the
// company already has one. The generated authcode is deliberately not read.
func (c *CompanyAuthcodeClient) CreateAuthcode(requestID, companyNumber, userID string) (bool, error) {
	status, err := c.send(requestID, companyNumber, "", nil, userID)
	if err != nil {
		return false, err
	}
	switch status {
	case http.StatusCreated:
		return true, nil
	case http.StatusConflict:
		return false, nil
	default:
		return false, fmt.Errorf("unexpected status returned from company-authcode-api create: %d", status)
	}
}

// NotifyOfficer asks company-authcode-api to post the company's authcode to the officer's usual
// residential address. company-authcode-api looks the address up itself, so none is sent.
func (c *CompanyAuthcodeClient) NotifyOfficer(requestID, companyNumber, officerID, userID string) error {
	body, err := json.Marshal(map[string]string{"officer_id": officerID})
	if err != nil {
		return err
	}
	status, err := c.send(requestID, companyNumber, "/notify", body, userID)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusAccepted:
		return nil
	case http.StatusNotFound:
		return ErrNotFound
	default:
		return fmt.Errorf("unexpected status returned from company-authcode-api notify: %d", status)
	}
}

func (c *CompanyAuthcodeClient) send(requestID, companyNumber, suffix string, body []byte, userID string) (int, error) {
	url := c.BaseURL + fmt.Sprintf(companyAuthcodePath, companyNumber) + suffix
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-Id", requestID)
	req.SetBasicAuth(c.APIKey, "")
	// The logged-in user who made the request, not the officer the letter is sent to
	if userID != "" {
		req.Header.Set(onBehalfOfHeader, userID)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("error calling company-authcode-api: %v", err)
	}
	if err := resp.Body.Close(); err != nil {
		log.Error(fmt.Errorf("error closing response body from company-authcode-api: %v", err))
	}
	return resp.StatusCode, nil
}
