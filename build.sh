#!/usr/bin/env bash
# 在 /tmp（原生文件系统）上编译静态二进制，避免 WSL 挂载盘 CGO 编译缓慢。
# 产出 ./tmdb-backup，供 Dockerfile 直接打包。
set -e

SRC_DIR="$(cd "$(dirname "$0")" && pwd)"
BUILD_DIR="$(mktemp -d /tmp/tmdb-build.XXXXXX)"

echo ">> 复制源码到 $BUILD_DIR"
cp -r "$SRC_DIR"/{cmd,internal,go.mod,go.sum} "$BUILD_DIR"/

echo ">> 编译静态二进制 (CGO)"
cd "$BUILD_DIR"
CGO_ENABLED=1 go build \
  -tags "sqlite_fts5" \
  -ldflags '-s -w -linkmode external -extldflags "-static"' \
  -o "$SRC_DIR/tmdb-backup" ./cmd/server

rm -rf "$BUILD_DIR"
echo ">> 完成: $SRC_DIR/tmdb-backup"
file "$SRC_DIR/tmdb-backup"
