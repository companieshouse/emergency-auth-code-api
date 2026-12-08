package service

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/companieshouse/chs.go/authentication"
	"github.com/companieshouse/chs.go/log"
	"github.com/companieshouse/emergency-auth-code-api/authcodeapi"
	"github.com/companieshouse/emergency-auth-code-api/config"
	"github.com/companieshouse/emergency-auth-code-api/dao"
	"github.com/companieshouse/emergency-auth-code-api/models"
	"github.com/companieshouse/emergency-auth-code-api/oracle"
	"github.com/companieshouse/emergency-auth-code-api/transformers"
)

const submitted = "submitted"

// AuthCodeRequestService contains the DAO for db access
type AuthCodeRequestService struct {
	DAO    dao.AuthcodeRequestDAOService
	Config *config.Config
}

// CreateAuthCodeRequest insert an auth code request into the database
func (s *AuthCodeRequestService) CreateAuthCodeRequest(requestDao *models.AuthCodeRequestResourceDao) error {

	err := s.DAO.InsertAuthCodeRequest(requestDao)
	if err != nil {
		err = fmt.Errorf("error creating AuthCode request: [%v]", err)
	}

	return err
}

// GetAuthCodeRequest returns an auth code request from the database
func (s *AuthCodeRequestService) GetAuthCodeRequest(authCodeRequestId string, createdBy authentication.AuthUserDetails) (*models.AuthCodeRequestResourceResponse, int) {
	authCodeRequest, err := s.DAO.GetAuthCodeRequest(authCodeRequestId)
	if err != nil {
		return nil, http.StatusInternalServerError
	}
	if authCodeRequest == nil {
		return nil, http.StatusNotFound
	}
	if createdBy.ID != authCodeRequest.Data.CreatedBy.ID {
		return nil, http.StatusForbidden
	}

	return transformers.AuthCodeRequestResourceDaoToResponse(authCodeRequest), http.StatusOK
}

// UpdateAuthCodeRequestOfficer updates the officer details in an authcode request
func (s *AuthCodeRequestService) UpdateAuthCodeRequestOfficer(
	authCodeReqDao *models.AuthCodeRequestResourceDao, authCodeRequestID string, officer *oracle.Officer) ResponseType {

	requestDao := models.AuthCodeRequestResourceDao{
		ID: authCodeRequestID,
		Data: models.AuthCodeRequestDataDao{
			OfficerID:       officer.ID,
			OfficerUraID:    officer.UsualResidentialAddress.ID,
			OfficerForename: officer.Forename,
			OfficerSurname:  officer.Surname,
		},
	}

	err := s.DAO.UpdateAuthCodeRequestOfficer(&requestDao)
	if err != nil {
		return Error
	}

	authCodeReqDao.Data.OfficerID = officer.ID
	authCodeReqDao.Data.OfficerUraID = officer.UsualResidentialAddress.ID
	authCodeReqDao.Data.OfficerForename = officer.Forename
	authCodeReqDao.Data.OfficerSurname = officer.Surname

	return Success
}

// UpdateAuthCodeRequestStatusSubmitted updates the status in a submitted authcode request
func (s *AuthCodeRequestService) UpdateAuthCodeRequestStatusSubmitted(authCodeReqDao *models.AuthCodeRequestResourceDao, authCodeRequestID string, companyHasAuthCode bool) ResponseType {

	submittedAt := time.Now().Truncate(time.Millisecond)

	requestDao := models.AuthCodeRequestResourceDao{
		ID: authCodeRequestID,
		Data: models.AuthCodeRequestDataDao{
			Status:      submitted,
			Type:        getLetterType(companyHasAuthCode),
			SubmittedAt: &submittedAt,
		},
	}

	err := s.DAO.UpdateAuthCodeRequestStatus(&requestDao)
	if err != nil {
		return Error
	}

	return Success
}

// SendAuthCodeRequest sends a letter item to the AuthCode API
func (s *AuthCodeRequestService) SendAuthCodeRequest(authCodeReqDao *models.AuthCodeRequestResourceDao, companyNumber, userEmail, authCodeRequestID string, companyHasAuthCode bool) ResponseType {
	// get Officer residential address
	companyOfficer, responseType, err := GetOfficerDetails(companyNumber, authCodeReqDao.Data.OfficerID)
	if err != nil || responseType == Error {
		log.Error(fmt.Errorf("error calling Oracle API to get officer: %v", err))
		return Error
	}

	if responseType == NotFound {
		log.Error(fmt.Errorf("officer not found"))
		return NotFound
	}

	var officerName string
	if companyOfficer.Forename != "" {
		officerName = fmt.Sprintf("%s %s", companyOfficer.Forename, companyOfficer.Surname)
	} else {
		officerName = companyOfficer.Surname
	}

	letterType := getLetterType(companyHasAuthCode)
	log.Info(fmt.Sprintf("company[%s] lettertype [%s]", companyNumber, letterType))

	AuthCodeItem := models.AuthCodeItem{
		Type:          "authcode_put",
		Email:         userEmail,
		CompanyNumber: companyNumber,
		CompanyName:   officerName,
		Address: models.Address{
			POBox: companyOfficer.UsualResidentialAddress.PoBox,
			// Premises is removed due to Premises being duplicated in AddressLine1
			// Premises:  companyOfficer.UsualResidentialAddress.Premises,
			AddressLine1: companyOfficer.UsualResidentialAddress.AddressLine1,
			AddressLine2: companyOfficer.UsualResidentialAddress.AddressLine2,
			Locality:     companyOfficer.UsualResidentialAddress.Locality,
			Region:       companyOfficer.UsualResidentialAddress.Region,
			PostalCode:   companyOfficer.UsualResidentialAddress.Postcode,
			Country:      companyOfficer.UsualResidentialAddress.Country,
		},
		Status: letterType,
	}

	err = sendAuthCodeAPI(
		s.Config,
		&AuthCodeItem,
		authCodeRequestID,
	)

	if err != nil {
		log.Error(err)
		return Error
	}

	return Success
}

// SendAuthCodeRequestViaCompanyAuthcodeAPI creates the company's authcode if it has none and asks
// company-authcode-api to post it to the selected officer's usual residential address. It returns whether
// the company already had an authcode, which makes the request a reminder rather than an application.
// userID is the logged-in user making the request, not the officer. Nothing is read from or written to MongoDB.
func (s *AuthCodeRequestService) SendAuthCodeRequestViaCompanyAuthcodeAPI(
	authCodeReqDao *models.AuthCodeRequestResourceDao, companyNumber, userID, authCodeRequestID string) (bool, ResponseType) {

	client := authcodeapi.NewCompanyAuthcodeClient(s.Config.CompanyAuthcodeAPIURL, s.Config.InternalAPIKey)

	created, err := client.CreateAuthcode(authCodeRequestID, companyNumber, userID)
	if err != nil {
		log.Error(fmt.Errorf("company[%s] error creating authcode via company-authcode-api: %v", companyNumber, err))
		return false, Error
	}
	companyHasAuthCode := !created
	log.Info(fmt.Sprintf("company[%s] lettertype [%s] via company-authcode-api", companyNumber, getLetterType(companyHasAuthCode)))

	err = client.NotifyOfficer(authCodeRequestID, companyNumber, authCodeReqDao.Data.OfficerID, userID)
	if errors.Is(err, authcodeapi.ErrNotFound) {
		log.Error(fmt.Errorf("company[%s] authcode or officer not found via company-authcode-api", companyNumber))
		return companyHasAuthCode, NotFound
	}
	if err != nil {
		log.Error(fmt.Errorf("company[%s] error requesting letter via company-authcode-api: %v", companyNumber, err))
		return companyHasAuthCode, Error
	}
	return companyHasAuthCode, Success
}

func sendAuthCodeAPI(cfg *config.Config, item *models.AuthCodeItem, authCodeRequestID string) (err error) {
	// determine which authcode path we should be using
	// by interrogating NewAuthCodeAPIFlow config flag
	var authCodeURL, authCodePath string
	if cfg.NewAuthCodeAPIFlow {
		authCodeURL = cfg.AuthCodeAPILocalURL
		authCodePath = fmt.Sprintf(cfg.AuthCodeAPILocalPath, item.CompanyNumber)
	} else {
		authCodeURL = cfg.QueueAPILocalURL
		authCodePath = cfg.QueueAPILocalPath
	}
	client := authcodeapi.NewClient(
		authCodeURL,
		authCodePath,
		cfg.InternalAPIKey,
	)
	err = client.SendAuthCodeItem(item, authCodeRequestID)
	return err
}

// GetAuthCodeReqDao returns an authcode request db object
func (s *AuthCodeRequestService) GetAuthCodeReqDao(authCodeRequestID, companyNumber string, createdBy authentication.AuthUserDetails) (*models.AuthCodeRequestResourceDao, ResponseType) {
	authCodeRequest, err := s.DAO.GetAuthCodeRequest(authCodeRequestID)
	if err != nil {
		return nil, Error
	}
	if authCodeRequest == nil {
		return nil, NotFound
	}

	if authCodeRequest.Data.CompanyNumber != companyNumber {
		return nil, InvalidData
	}

	if createdBy.ID != authCodeRequest.Data.CreatedBy.ID {
		return nil, Forbidden
	}

	return authCodeRequest, Success
}

func getLetterType(companyHasAuthCode bool) string {
	if companyHasAuthCode {
		return "reminder"
	}
	return "apply"
}

// CheckMultipleCorporateBodySubmissions calls the DB to check for multiple company submissions
func (s *AuthCodeRequestService) CheckMultipleCorporateBodySubmissions(companyNumber string) (bool, error) {

	multipleSubmissions, err := s.DAO.CheckMultipleCorporateBodySubmissions(companyNumber)

	if err != nil {
		log.Error(fmt.Errorf("error checking corporate body submissions: %v", err))
		return false, err
	}

	return multipleSubmissions, nil
}

// CheckMultipleUserSubmissions calls the DB to check for multiple user submissions
func (s *AuthCodeRequestService) CheckMultipleUserSubmissions(email string) (bool, error) {

	multipleSubmissions, err := s.DAO.CheckMultipleUserSubmissions(email)

	if err != nil {
		log.Error(fmt.Errorf("error checking user submissions: %v", err))
		return false, err
	}

	return multipleSubmissions, nil
}
