# emergency-auth-code-api

[![GoDoc](https://godoc.org/github.com/companieshouse/emergency-auth-code-api?status.svg)](https://godoc.org/github.com/companieshouse/emergency-auth-code-api)

Temporary - Server side application for the emergency auth code solution.


## Requirements

In order to run this service locally, you will need:

- [Go](https://golang.org/doc/install)
- [Git](https://git-scm.com/downloads)
- [MongoDB](https://www.mongodb.com/)
 

## Getting Started

1. Clone this repository: `go get github.com/companieshouse/emergency-auth-code-api`
1. Build the executable: `make build`
1. To run in the `docker-chs-development` environment (development mode), build the Linux binary the image copies in first, as `chs-dev` does not compile Go services: `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o ecs-image-build/app/emergency-auth-code-api` (or run `./build-docker-local.sh`). Repeat after code changes.


## Configuration

| Variable                            | Default | Description                       |
|:------------------------------------|:-------:|:----------------------------------|
| `BIND_ADDR`                         |   `-`   | The host:port to bind to          |
| `MONGODB_URL`                       |   `-`   | The mongo DB connection string    |
| `MONGO_AUTHCODE_DATABASE`           |   `-`   | Authcode mongo database           |
| `MONGO_AUTHCODE_COLLECTION`         |   `-`   | Authcode mongo collection         |
| `MONGO_AUTHCODE_REQUEST_DATABASE`   |   `-`   | Authcode Request mongo database   |
| `MONGO_AUTHCODE_REQUEST_COLLECTION` |   `-`   | Authcode Request mongo collection |
| `ORACLE_QUERY_API_URL`              |   `-`   | URL of the Oracle Query API       |
| `FEATURE_FLAG_COMPANY_AUTHCODE_API_02122026` | `true` | When not `false`, a submitted request creates the authcode if needed and asks company-authcode-api to post it to the selected officer (`POST .../authcode` then `.../authcode/notify` with `officer_id`, sent with `X-On-Behalf-Of-User-Id` set to the logged-in user). The authcode MongoDB collection and chs-authcode-api are not used. Set to `false` for the legacy flow. |
| `COMPANY_AUTHCODE_API_URL`          |   `-`   | Base URL routed through ERIC to company-authcode-api (needed when the flag is on) |
| `QUEUE_API_LOCAL_URL`               |   `-`   | URL of the Queue API              |

## Endpoints

| Method   | Path                                                                         | Description                   |
|:---------|:-----------------------------------------------------------------------------|:------------------------------|
| **GET**  | `/emergency-auth-code-service/healthcheck`                                   | Standard healthcheck endpoint |
| **GET**  | `emergency-auth-code-service/company/{company_number}/officers`              | Get list of eligible officers |
| **GET**  | `emergency-auth-code-service/company/{company_number}/officers/{officer_id}` | Get officer details           |
| **POST** | `emergency-auth-code-service/auth-code-requests`                             | Create auth code request      |
| **GET**  | `emergency-auth-code-service/auth-code-requests/{auth_code_request_id}`      | Get auth code request         |
| **PUT**  | `emergency-auth-code-service/auth-code-requests/{auth_code_request_id}`      | Update auth code request      |
