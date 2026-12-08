// Package config defines the environment variable and command-line flags
package config

import (
	"strconv"
	"sync"

	"github.com/companieshouse/gofigure"
)

var cfg *Config
var mtx sync.Mutex

// Config defines the configuration options for this service.
type Config struct {
	BindAddr                       string   `env:"BIND_ADDR"                         flag:"bind-addr"                           flagDesc:"Bind address"`
	MongoDBURL                     string   `env:"MONGODB_URL"                       flag:"mongodb-url"                         flagDesc:"MongoDB server URL"`
	MongoAuthcodeDatabase          string   `env:"MONGO_AUTHCODE_DATABASE"           flag:"mongodb-authcode-database"           flagDesc:"MongoDB database for auth code data"`
	MongoAuthCodeCollection        string   `env:"MONGO_AUTHCODE_COLLECTION"         flag:"mongodb-authcode-collection"         flagDesc:"The name of the mongodb auth code collection"`
	MongoAuthcodeRequestDatabase   string   `env:"MONGO_AUTHCODE_REQUEST_DATABASE"   flag:"mongodb-authcode-request-database"   flagDesc:"MongoDB database for auth code request data"`
	MongoAuthCodeRequestCollection string   `env:"MONGO_AUTHCODE_REQUEST_COLLECTION" flag:"mongodb-authcode-request-collection" flagDesc:"The name of the mongodb auth code request collection"`
	OracleQueryAPIURL              string   `env:"ORACLE_QUERY_API_URL"              flag:"oracle-query-api-url"                flagDesc:"Oracle Query API URL"`
	QueueAPILocalURL               string   `env:"QUEUE_API_LOCAL_URL"               flag:"queue-api-local-url"                 flagDesc:"Queue API Local URL"`
	AuthCodeAPILocalURL            string   `env:"AUTHCODE_API_LOCAL_URL"            flag:"authcode-api-local-url"              flagDesc:"AuthCode API Local URL"`
	QueueAPILocalPath              string   `env:"QUEUE_API_LOCAL_PATH"              flag:"queue-api-local-path"                flagDesc:"Queue API Local Path"`
	AuthCodeAPILocalPath           string   `env:"AUTHCODE_API_LOCAL_PATH"           flag:"authcode-api-local-path"             flagDesc:"AuthCode API Local Path"`
	BrokerAddr                     []string `env:"KAFKA_BROKER_ADDR"                 flag:"broker-addr"                         flagDesc:"Kafka broker address"`
	SchemaRegistryURL              string   `env:"SCHEMA_REGISTRY_URL"               flag:"schema-registry-url"                 flagDesc:"Schema registry url"`
	CHSURL                         string   `env:"CHS_URL"                           flag:"chs-url"                             flagDesc:"CHS URL"`
	APIBaseURL                     string   `env:"API_URL"                           flag:"api-base-url"                        flagDesc:"API Base URL"`
	CHSAPIKey                      string   `env:"CHS_API_KEY"                       flag:"chs-api-key"                         flagDesc:"API access key"`
	InternalAPIKey                 string   `env:"API_KEY"                           flag:"internal-api-key"                    flagDesc:"API access key (internal privileges)"`
	NewAuthCodeAPIFlow             bool     `env:"NEW_AUTHCODE_API_FLOW"             flag:"new-authcode-api-flow"               flagDesc:"New AuthCode API Flow ['true'|'false']"`
	FeatureFlagCompanyAuthcodeAPI  string   `env:"FEATURE_FLAG_COMPANY_AUTHCODE_API_02122026" flag:"feature-flag-company-authcode-api" flagDesc:"Use company-authcode-api for authcodes instead of MongoDB and chs-authcode-api ['true'|'false'], on unless 'false'"`
	CompanyAuthcodeAPIURL          string   `env:"COMPANY_AUTHCODE_API_URL"          flag:"company-authcode-api-url"            flagDesc:"Company Authcode API URL (base URL routed through ERIC)"`
	ChsKafkaApiURL                 string   `env:"CHS_KAFKA_API_URL"                 flag:"chs-kafka-api-url"                   flagDesc:"CHS Kafka API URL"`
}

// CompanyAuthcodeAPIEnabled reports whether authcodes are handled by company-authcode-api. Like the other
// services the feature is on unless the flag is explicitly set to false.
func (c *Config) CompanyAuthcodeAPIEnabled() bool {
	enabled, err := strconv.ParseBool(c.FeatureFlagCompanyAuthcodeAPI)
	return err != nil || enabled
}

// Get returns a pointer to a Config instance populated with values from environment or command-line flags
func Get() (*Config, error) {
	mtx.Lock()
	defer mtx.Unlock()

	if cfg != nil {
		return cfg, nil
	}

	cfg = &Config{}

	err := gofigure.Gofigure(cfg)
	if err != nil {
		return nil, err
	}

	return cfg, nil
}
