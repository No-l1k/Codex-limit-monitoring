FROM alpine:3.23
RUN mkdir -p /data && chown 10001:10001 /data
COPY --chmod=755 bin/limit /limit
USER 10001:10001
ENTRYPOINT ["/limit"]
