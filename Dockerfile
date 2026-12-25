# 使用宿主预编译的静态二进制（避免在 WSL 挂载盘上做 CGO 编译，极慢）
# 构建前先执行： ./build.sh   （生成静态 tmdb-backup）
FROM alpine:3.19

WORKDIR /app

RUN sed -i 's#dl-cdn.alpinelinux.org#mirrors.aliyun.com#g' /etc/apk/repositories && \
    apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai

COPY tmdb-backup /app/tmdb-backup
COPY config.yaml /app/config.yaml

VOLUME ["/app/data"]
EXPOSE 8080

ENTRYPOINT ["/app/tmdb-backup", "-config", "/app/config.yaml"]
CMD ["-mode", "serve", "-auto-crawl=false"]
