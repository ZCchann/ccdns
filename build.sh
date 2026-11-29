#!/bin/bash

set -e

# 自动获取 Git 信息
VERSION=$(git describe --tags --abbrev=0)
GIT_COMMIT=$(git rev-parse --short HEAD)
GIT_BRANCH=$(git rev-parse --abbrev-ref HEAD)
BUILD_TIME=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
BUILD_BY="${BUILD_BY:-local}"

echo "================================"
echo "Version:    ${VERSION}"
echo "Commit:     ${GIT_COMMIT}"
echo "Branch:     ${GIT_BRANCH}"
echo "Build Time: ${BUILD_TIME}"
echo "Build By:   ${BUILD_BY}"
echo "================================"

# 构建 Docker 镜像
docker build \
    --build-arg VERSION="${VERSION}" \
    --build-arg GIT_COMMIT="${GIT_COMMIT}" \
    --build-arg GIT_BRANCH="${GIT_BRANCH}" \
    --build-arg BUILD_TIME="${BUILD_TIME}" \
    --build-arg BUILD_BY="${BUILD_BY}" \
    -t ccdns-resolver:latest \
    -t ccdns-resolver:${VERSION} .
