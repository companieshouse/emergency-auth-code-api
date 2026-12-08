package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/companieshouse/chs.go/authentication"
	"github.com/companieshouse/emergency-auth-code-api/config"
	"github.com/companieshouse/emergency-auth-code-api/dao"
	"github.com/companieshouse/emergency-auth-code-api/mocks"
	"github.com/companieshouse/emergency-auth-code-api/models"
	"github.com/companieshouse/emergency-auth-code-api/service"
	"github.com/companieshouse/go-session-handler/httpsession"
	"github.com/companieshouse/go-session-handler/session"
	"github.com/golang/mock/gomock"
	"github.com/gorilla/mux"
	"github.com/jarcoal/httpmock"
	. "github.com/smartystreets/goconvey/convey"
)

func serveUpdateAuthCodeRequestHandler(
	ctx context.Context,
	t *testing.T,
	reqBody *models.AuthCodeRequest,
	authCodeReqID string,
	daoSvc dao.AuthcodeDAOService,
	daoReqSvc dao.AuthcodeRequestDAOService,
	cfg *config.Config) *httptest.ResponseRecorder {

	authCodeSvc := &service.AuthCodeService{
		Config: cfg,
	}
	authCodeReqSvc := &service.AuthCodeRequestService{
		Config: cfg,
	}

	if daoSvc != nil {
		authCodeSvc.DAO = daoSvc
	}
	if daoReqSvc != nil {
		authCodeReqSvc.DAO = daoReqSvc
	}

	var body io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			t.Fatal("failed to marshal request body")
		}
		body = bytes.NewReader(b)
	}

	ctx = context.WithValue(ctx, httpsession.ContextKeySession, &session.Session{})

	h := UpdateAuthCodeRequest(authCodeSvc, authCodeReqSvc)
	req := httptest.NewRequest(http.MethodPost, "/", body).WithContext(ctx)

	if authCodeReqID != "" {
		req = mux.SetURLVars(req, map[string]string{"auth_code_request_id": authCodeReqID})
	}

	res := httptest.NewRecorder()

	h.ServeHTTP(res, req)

	return res
}

// Mock function for successful preparing and sending of kafka message
func mockSendEmailKafkaMessage(emailAddress string) error {
	return nil
}

func TestUnitUpdateAuthCodeRequestHandler(t *testing.T) {
	// build test config
	cfg, _ := config.Get()
	cfg.NewAuthCodeAPIFlow = false
	cfg.FeatureFlagCompanyAuthcodeAPI = "false"
	cfg.QueueAPILocalURL = "http://local.test"
	cfg.QueueAPILocalPath = "/api/queue/authcode"
	cfg.ChsKafkaApiURL = "http://test.test"

	Convey("UpdateAuthCodeRequestHandler tests", t, func() {
		httpmock.Activate()
		defer httpmock.DeactivateAndReset()

		Convey("authcode resource must be in context", func() {
			res := serveUpdateAuthCodeRequestHandler(context.Background(), t, nil, "", nil, nil, cfg)

			So(res.Code, ShouldEqual, http.StatusBadRequest)
			So(res.Body.String(), ShouldStartWith, `{"message":"failed to read request body"}`)
		})

		Convey("user details missing from context", func() {
			res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, nil), t, &models.AuthCodeRequest{}, "", nil, nil, cfg)
			So(res.Code, ShouldEqual, http.StatusUnauthorized)
			So(res.Body.String(), ShouldStartWith, `{"message":"user details not in request context"}`)
		})

		Convey("authcode request ID missing from request", func() {
			res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{}, "", nil, nil, cfg)
			So(res.Code, ShouldEqual, http.StatusBadRequest)
			So(res.Body.String(), ShouldStartWith, `{"message":"auth code request ID missing from request"}`)
		})

		Convey("company number missing from request", func() {
			res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{}, "123", nil, nil, cfg)
			So(res.Code, ShouldEqual, http.StatusBadRequest)
			So(res.Body.String(), ShouldStartWith, `{"message":"company number missing from request"}`)
		})

		Convey("no valid changes", func() {
			res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321"}, "123", nil, nil, cfg)
			So(res.Code, ShouldEqual, http.StatusBadRequest)
			So(res.Body.String(), ShouldStartWith, `{"message":"no valid changes supplied"}`)
		})

		Convey("error reading authcode request", func() {
			mockCtrl := gomock.NewController(t)
			defer mockCtrl.Finish()

			authCodeDaoResponse := models.AuthCodeRequestResourceDao{
				Data: models.AuthCodeRequestDataDao{
					CompanyNumber: "87654321",
					Status:        "submitted",
				},
			}

			mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
			mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, fmt.Errorf("error"))

			res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", OfficerID: "98765432"}, "123", nil, mockDaoReqService, cfg)
			So(res.Code, ShouldEqual, http.StatusInternalServerError)
			So(res.Body.String(), ShouldStartWith, `{"message":"error reading auth code request"}`)
		})

		Convey("error reading authcode request - createdBy mismatch", func() {
			mockCtrl := gomock.NewController(t)
			defer mockCtrl.Finish()

			authCodeDaoResponse := models.AuthCodeRequestResourceDao{
				Data: models.AuthCodeRequestDataDao{
					CompanyNumber: "87654321",
					Status:        "submitted",
					CreatedBy:     models.CreatedByDao{ID: "123"},
				},
			}

			mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
			mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil)

			res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{ID: "321"}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", OfficerID: "98765432"}, "123", nil, mockDaoReqService, cfg)
			So(res.Code, ShouldEqual, http.StatusForbidden)
			So(res.Body.String(), ShouldStartWith, `{"message":"error reading auth code request"}`)
		})

		Convey("request already submitted", func() {
			mockCtrl := gomock.NewController(t)
			defer mockCtrl.Finish()

			authCodeDaoResponse := models.AuthCodeRequestResourceDao{
				Data: models.AuthCodeRequestDataDao{
					CompanyNumber: "87654321",
					Status:        "submitted",
				},
			}

			mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
			mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil)

			res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", OfficerID: "98765432"}, "123", nil, mockDaoReqService, cfg)
			So(res.Code, ShouldEqual, http.StatusBadRequest)
			So(res.Body.String(), ShouldStartWith, `{"message":"request already submitted"}`)
		})

		Convey("officer update", func() {

			Convey("error calling Oracle API", func() {
				mockCtrl := gomock.NewController(t)
				defer mockCtrl.Finish()

				authCodeDaoResponse := models.AuthCodeRequestResourceDao{
					Data: models.AuthCodeRequestDataDao{
						CompanyNumber: "87654321",
					},
				}

				mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
				mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil)

				res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", OfficerID: "98765432"}, "123", nil, mockDaoReqService, cfg)
				So(res.Code, ShouldEqual, http.StatusInternalServerError)
				So(res.Body.String(), ShouldStartWith, `{"message":"there was a problem communicating with the Oracle API"}`)
			})

			Convey("officer not found", func() {
				mockCtrl := gomock.NewController(t)
				defer mockCtrl.Finish()

				authCodeDaoResponse := models.AuthCodeRequestResourceDao{
					Data: models.AuthCodeRequestDataDao{
						CompanyNumber: "87654321",
					},
				}

				mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
				mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil)

				httpmock.Activate()
				defer httpmock.DeactivateAndReset()
				responder := httpmock.NewStringResponder(http.StatusNotFound, "")
				httpmock.RegisterResponder(http.MethodGet, "/emergency-auth-code/company/87654321/eligible-officers/98765432", responder)

				res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", OfficerID: "98765432"}, "123", nil, mockDaoReqService, cfg)
				So(res.Code, ShouldEqual, http.StatusNotFound)
				So(res.Body.String(), ShouldStartWith, `{"message":"No officer found"}`)
			})

			Convey("error updating officer details - error", func() {
				mockCtrl := gomock.NewController(t)
				defer mockCtrl.Finish()

				authCodeDaoResponse := models.AuthCodeRequestResourceDao{
					Data: models.AuthCodeRequestDataDao{
						CompanyNumber: "87654321",
					},
				}

				mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
				mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil)
				mockDaoReqService.EXPECT().UpdateAuthCodeRequestOfficer(gomock.Any()).Return(fmt.Errorf("error"))

				httpmock.Activate()
				defer httpmock.DeactivateAndReset()
				responder := httpmock.NewStringResponder(http.StatusOK, `{"total_results":1}`)
				httpmock.RegisterResponder(http.MethodGet, "/emergency-auth-code/company/87654321/eligible-officers/98765432", responder)

				res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", OfficerID: "98765432"}, "123", nil, mockDaoReqService, cfg)
				So(res.Code, ShouldEqual, http.StatusInternalServerError)
				So(res.Body.String(), ShouldStartWith, `{"message":"error updating officer details in authcode request"}`)
			})

			Convey("successful officer update", func() {
				mockCtrl := gomock.NewController(t)
				defer mockCtrl.Finish()

				authCodeDaoResponse := models.AuthCodeRequestResourceDao{
					Data: models.AuthCodeRequestDataDao{
						CompanyNumber: "87654321",
					},
				}

				mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
				mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil).AnyTimes()
				mockDaoReqService.EXPECT().UpdateAuthCodeRequestOfficer(gomock.Any()).Return(nil)

				httpmock.Activate()
				defer httpmock.DeactivateAndReset()
				responder := httpmock.NewStringResponder(http.StatusOK, `{"total_results":1}`)
				httpmock.RegisterResponder(http.MethodGet, "/emergency-auth-code/company/87654321/eligible-officers/98765432", responder)

				res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", OfficerID: "98765432"}, "123", nil, mockDaoReqService, cfg)
				So(res.Code, ShouldEqual, http.StatusOK)
				So(res.Body.String(), ShouldContainSubstring, `"company_number":"87654321"`)
			})

		})

		Convey("status update", func() {
			Convey("no officer details", func() {
				mockCtrl := gomock.NewController(t)
				defer mockCtrl.Finish()

				authCodeDaoResponse := models.AuthCodeRequestResourceDao{
					Data: models.AuthCodeRequestDataDao{
						CompanyNumber: "87654321",
					},
				}

				mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
				mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil)

				res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", Status: "submitted"}, "123", nil, mockDaoReqService, cfg)
				So(res.Code, ShouldEqual, http.StatusBadRequest)
				So(res.Body.String(), ShouldStartWith, `{"message":"officer details not supplied"}`)
			})

			Convey("error retrieving authcode", func() {
				mockCtrl := gomock.NewController(t)
				defer mockCtrl.Finish()

				authCodeDaoResponse := models.AuthCodeRequestResourceDao{
					Data: models.AuthCodeRequestDataDao{
						CompanyNumber: "87654321",
						OfficerID:     "321",
					},
				}

				mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
				mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil)

				mockDaoAuthcodeService := mocks.NewMockAuthcodeDAOService(mockCtrl)
				mockDaoAuthcodeService.EXPECT().CompanyHasAuthCode(gomock.Any()).Return(false, fmt.Errorf("error"))
				mockDaoAuthcodeService.EXPECT().UpsertEmptyAuthCode(gomock.Any()).Return(nil)

				res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", Status: "submitted"}, "123", mockDaoAuthcodeService, mockDaoReqService, cfg)
				So(res.Code, ShouldEqual, http.StatusInternalServerError)
				So(res.Body.String(), ShouldStartWith, `{"message":"error retrieving Auth Code from DB"}`)
			})

			Convey("error sending status queue item", func() {
				mockCtrl := gomock.NewController(t)
				defer mockCtrl.Finish()

				authCodeDaoResponse := models.AuthCodeRequestResourceDao{
					Data: models.AuthCodeRequestDataDao{
						CompanyNumber: "87654321",
						OfficerID:     "321",
					},
				}

				mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
				mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil)

				mockDaoAuthcodeService := mocks.NewMockAuthcodeDAOService(mockCtrl)
				mockDaoAuthcodeService.EXPECT().CompanyHasAuthCode(gomock.Any()).Return(false, nil)
				mockDaoAuthcodeService.EXPECT().UpsertEmptyAuthCode(gomock.Any()).Return(nil)

				res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", Status: "submitted"}, "123", mockDaoAuthcodeService, mockDaoReqService, cfg)
				So(res.Code, ShouldEqual, http.StatusInternalServerError)
				So(res.Body.String(), ShouldStartWith, `{"message":"error sending queue item"}`)
			})

			Convey("officer not found", func() {
				mockCtrl := gomock.NewController(t)
				defer mockCtrl.Finish()

				authCodeDaoResponse := models.AuthCodeRequestResourceDao{
					Data: models.AuthCodeRequestDataDao{
						CompanyNumber: "87654321",
						OfficerID:     "321",
					},
				}

				mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
				mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil)

				mockDaoAuthcodeService := mocks.NewMockAuthcodeDAOService(mockCtrl)
				mockDaoAuthcodeService.EXPECT().CompanyHasAuthCode(gomock.Any()).Return(false, nil)
				mockDaoAuthcodeService.EXPECT().UpsertEmptyAuthCode(gomock.Any()).Return(nil)

				httpmock.Activate()
				defer httpmock.DeactivateAndReset()
				responder := httpmock.NewStringResponder(http.StatusNotFound, "")
				httpmock.RegisterResponder(http.MethodGet, "/emergency-auth-code/company/87654321/eligible-officers/321", responder)

				res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", Status: "submitted"}, "123", mockDaoAuthcodeService, mockDaoReqService, cfg)
				So(res.Code, ShouldEqual, http.StatusNotFound)
				So(res.Body.String(), ShouldStartWith, `{"message":"officer not found"}`)

			})

			Convey("error updating status", func() {
				mockCtrl := gomock.NewController(t)
				defer mockCtrl.Finish()

				authCodeDaoResponse := models.AuthCodeRequestResourceDao{
					Data: models.AuthCodeRequestDataDao{
						CompanyNumber: "87654321",
						OfficerID:     "321",
					},
				}

				mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
				mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil)
				mockDaoReqService.EXPECT().UpdateAuthCodeRequestStatus(gomock.Any()).Return(fmt.Errorf("error"))

				mockDaoAuthcodeService := mocks.NewMockAuthcodeDAOService(mockCtrl)
				mockDaoAuthcodeService.EXPECT().CompanyHasAuthCode(gomock.Any()).Return(false, nil)
				mockDaoAuthcodeService.EXPECT().UpsertEmptyAuthCode(gomock.Any()).Return(nil)

				httpmock.Activate()
				defer httpmock.DeactivateAndReset()
				responder := httpmock.NewStringResponder(http.StatusOK, `{"total_results":1}`)
				httpmock.RegisterResponder(http.MethodGet, "/emergency-auth-code/company/87654321/eligible-officers/321", responder)
				queueAPIResponder := httpmock.NewStringResponder(http.StatusOK, `{}`)
				httpmock.RegisterResponder(http.MethodPost, cfg.QueueAPILocalPath, queueAPIResponder)

				res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", Status: "submitted"}, "123", mockDaoAuthcodeService, mockDaoReqService, cfg)
				So(res.Code, ShouldEqual, http.StatusInternalServerError)
				So(res.Body.String(), ShouldStartWith, `{"message":"error updating status"}`)
			})

			Convey("successful status update", func() {
				mockCtrl := gomock.NewController(t)
				defer mockCtrl.Finish()

				authCodeDaoResponse := models.AuthCodeRequestResourceDao{
					Data: models.AuthCodeRequestDataDao{
						CompanyNumber: "87654321",
						OfficerID:     "321",
					},
				}

				mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
				mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil).AnyTimes()
				mockDaoReqService.EXPECT().UpdateAuthCodeRequestStatus(gomock.Any()).Return(nil)

				mockDaoAuthcodeService := mocks.NewMockAuthcodeDAOService(mockCtrl)
				mockDaoAuthcodeService.EXPECT().CompanyHasAuthCode(gomock.Any()).Return(false, nil)
				mockDaoAuthcodeService.EXPECT().UpsertEmptyAuthCode(gomock.Any()).Return(nil)

				httpmock.Activate()
				defer httpmock.DeactivateAndReset()
				responder := httpmock.NewStringResponder(http.StatusOK, `{"total_results":1}`)
				httpmock.RegisterResponder(http.MethodGet, "/emergency-auth-code/company/87654321/eligible-officers/321", responder)
				queueAPIResponder := httpmock.NewStringResponder(http.StatusOK, `{}`)
				httpmock.RegisterResponder(http.MethodPost, cfg.QueueAPILocalPath, queueAPIResponder)
				kafkaAPIResponder := httpmock.NewStringResponder(http.StatusOK, ``)
				httpmock.RegisterResponder(http.MethodPost, fmt.Sprintf("%s/send-email", cfg.ChsKafkaApiURL), kafkaAPIResponder)

				res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", Status: "submitted"}, "123", mockDaoAuthcodeService, mockDaoReqService, cfg)
				So(res.Code, ShouldEqual, http.StatusOK)
				So(res.Body.String(), ShouldContainSubstring, `"company_number":"87654321"`)
			})
		})
	})
}

func TestUnitUpdateAuthCodeRequestHandlerAuthCodeAPIAuthCodeFlow(t *testing.T) {
	Convey("UpdateAuthCodeRequestHandler update test - authcode api flow - success", t, func() {
		httpmock.Activate()
		defer httpmock.DeactivateAndReset()

		Convey("successful status update", func() {
			// build test config
			cfg, _ := config.Get()
			cfg.NewAuthCodeAPIFlow = true
			cfg.FeatureFlagCompanyAuthcodeAPI = "false"
			cfg.AuthCodeAPILocalURL = "http://local.test"
			cfg.AuthCodeAPILocalPath = "/private/company/%s/authcode/request"

			mockCtrl := gomock.NewController(t)
			defer mockCtrl.Finish()

			authCodeDaoResponse := models.AuthCodeRequestResourceDao{
				Data: models.AuthCodeRequestDataDao{
					CompanyNumber: "87654321",
					OfficerID:     "321",
				},
			}

			mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
			mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil).AnyTimes()
			mockDaoReqService.EXPECT().UpdateAuthCodeRequestStatus(gomock.Any()).Return(nil)

			mockDaoAuthcodeService := mocks.NewMockAuthcodeDAOService(mockCtrl)
			mockDaoAuthcodeService.EXPECT().CompanyHasAuthCode(gomock.Any()).Return(false, nil)
			mockDaoAuthcodeService.EXPECT().UpsertEmptyAuthCode(gomock.Any()).Return(nil)

			httpmock.Activate()
			defer httpmock.DeactivateAndReset()
			responder := httpmock.NewStringResponder(http.StatusOK, `{"total_results":1}`)
			httpmock.RegisterResponder(http.MethodGet, "/emergency-auth-code/company/87654321/eligible-officers/321", responder)
			queueAPIResponder := httpmock.NewStringResponder(http.StatusOK, `{}`)
			httpmock.RegisterResponder(http.MethodPost, fmt.Sprintf(cfg.AuthCodeAPILocalPath, authCodeDaoResponse.Data.CompanyNumber), queueAPIResponder)

			res := serveUpdateAuthCodeRequestHandler(context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{}), t, &models.AuthCodeRequest{CompanyNumber: "87654321", Status: "submitted"}, "123", mockDaoAuthcodeService, mockDaoReqService, cfg)
			So(res.Code, ShouldEqual, http.StatusOK)
			So(res.Body.String(), ShouldContainSubstring, `"company_number":"87654321"`)
		})
	})
}

func TestUnitUpdateAuthCodeRequestHandlerCompanyAuthcodeAPI(t *testing.T) {
	const createURL = "http://company-authcode.test/private/company-authcode-api/company/87654321/authcode"

	submit := func(createStatus, notifyStatus int) (*httptest.ResponseRecorder, *models.AuthCodeRequestResourceDao, *http.Request, *http.Request) {
		cfg, _ := config.Get()
		cfg.FeatureFlagCompanyAuthcodeAPI = "true"
		cfg.CompanyAuthcodeAPIURL = "http://company-authcode.test"
		cfg.ChsKafkaApiURL = "http://test.test"

		mockCtrl := gomock.NewController(t)
		defer mockCtrl.Finish()

		authCodeDaoResponse := models.AuthCodeRequestResourceDao{
			Data: models.AuthCodeRequestDataDao{CompanyNumber: "87654321", OfficerID: "321", CreatedBy: models.CreatedByDao{ID: "user-1"}},
		}
		var statusUpdate models.AuthCodeRequestResourceDao
		mockDaoReqService := mocks.NewMockAuthcodeRequestDAOService(mockCtrl)
		mockDaoReqService.EXPECT().GetAuthCodeRequest("123").Return(&authCodeDaoResponse, nil).AnyTimes()
		mockDaoReqService.EXPECT().UpdateAuthCodeRequestStatus(gomock.Any()).DoAndReturn(
			func(r *models.AuthCodeRequestResourceDao) error { statusUpdate = *r; return nil }).AnyTimes()

		// No expectations: any MongoDB authcode access by the handler fails the test
		mockDaoAuthcodeService := mocks.NewMockAuthcodeDAOService(mockCtrl)

		httpmock.Activate()
		defer httpmock.DeactivateAndReset()
		var createReq, notifyReq *http.Request
		httpmock.RegisterResponder(http.MethodPost, createURL, func(r *http.Request) (*http.Response, error) {
			createReq = r
			return httpmock.NewStringResponse(createStatus, ""), nil
		})
		httpmock.RegisterResponder(http.MethodPost, createURL+"/notify", func(r *http.Request) (*http.Response, error) {
			notifyReq = r
			return httpmock.NewStringResponse(notifyStatus, ""), nil
		})
		httpmock.RegisterResponder(http.MethodPost, "http://test.test/send-email", httpmock.NewStringResponder(http.StatusOK, ""))

		ctx := context.WithValue(context.Background(), authentication.ContextKeyUserDetails, authentication.AuthUserDetails{ID: "user-1", Email: "user@example.com"})
		res := serveUpdateAuthCodeRequestHandler(ctx, t, &models.AuthCodeRequest{CompanyNumber: "87654321", Status: "submitted"}, "123", mockDaoAuthcodeService, mockDaoReqService, cfg)
		return res, &statusUpdate, createReq, notifyReq
	}

	Convey("UpdateAuthCodeRequestHandler - company-authcode-api flow", t, func() {
		Convey("new authcode is created and the officer is notified as an application", func() {
			res, statusUpdate, createReq, notifyReq := submit(http.StatusCreated, http.StatusAccepted)
			So(res.Code, ShouldEqual, http.StatusOK)
			So(statusUpdate.Data.Type, ShouldEqual, "apply")
			So(createReq.Header.Get("X-On-Behalf-Of-User-Id"), ShouldEqual, "user-1")
			So(notifyReq.Header.Get("X-On-Behalf-Of-User-Id"), ShouldEqual, "user-1")
			body, _ := io.ReadAll(notifyReq.Body)
			So(string(body), ShouldEqual, `{"officer_id":"321"}`)
		})

		Convey("existing authcode is notified as a reminder", func() {
			res, statusUpdate, _, notifyReq := submit(http.StatusConflict, http.StatusAccepted)
			So(res.Code, ShouldEqual, http.StatusOK)
			So(statusUpdate.Data.Type, ShouldEqual, "reminder")
			So(notifyReq, ShouldNotBeNil)
		})

		Convey("officer not found by company-authcode-api", func() {
			res, _, _, _ := submit(http.StatusConflict, http.StatusNotFound)
			So(res.Code, ShouldEqual, http.StatusNotFound)
			So(res.Body.String(), ShouldStartWith, `{"message":"officer not found"}`)
		})

		Convey("notification rejected downstream", func() {
			res, _, _, _ := submit(http.StatusConflict, http.StatusBadGateway)
			So(res.Code, ShouldEqual, http.StatusInternalServerError)
			So(res.Body.String(), ShouldStartWith, `{"message":"error sending queue item"}`)
		})

		Convey("authcode creation fails", func() {
			res, _, _, notifyReq := submit(http.StatusInternalServerError, http.StatusAccepted)
			So(res.Code, ShouldEqual, http.StatusInternalServerError)
			So(notifyReq, ShouldBeNil)
		})
	})
}
