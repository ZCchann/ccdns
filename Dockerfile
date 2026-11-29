FROM golang:1.26.11-alpine3.24 AS builder

WORKDIR /app
# 编译参数
ARG VERSION=dev
ARG GIT_COMMIT=unknown
ARG GIT_BRANCH=unknown
ARG BUILD_TIME=unknown
ARG BUILD_BY=docker

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN MODULE=$(go list -m) && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build \
    -ldflags "\
    -X ${MODULE}/initialize/version.Version=${VERSION} \
    -X ${MODULE}/initialize/version.GitCommit=${GIT_COMMIT} \
    -X ${MODULE}/initialize/version.GitBranch=${GIT_BRANCH} \
    -X ${MODULE}/initialize/version.BuildTime=${BUILD_TIME} \
    -X ${MODULE}/initialize/version.BuildBy=${BUILD_BY} \
    " \
    -o /app/app .

FROM alpine:3.24

WORKDIR /app

COPY --from=builder /app/app ./
# 不需要复制conf了，用volume挂载本地的

RUN chmod +x ./app

EXPOSE 5000

CMD ["./app"]