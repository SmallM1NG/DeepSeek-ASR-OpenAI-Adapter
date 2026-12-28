# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY internal/ ./internal/

ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH \
    go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/deepseek-asr-openai-adapter .

# Runtime stage shared with the Docker release package.
FROM alpine:3.23 AS runtime
LABEL org.opencontainers.image.title="DeepSeek ASR OpenAI Adapter"
ARG WITH_FFMPEG=false
RUN apk add --no-cache ca-certificates && \
    if [ "$WITH_FFMPEG" = "true" ]; then apk add --no-cache ffmpeg; fi
WORKDIR /app
COPY LICENSE THIRD-PARTY-LICENSES.txt /usr/share/doc/deepseek-asr-openai-adapter/
COPY --from=build --chmod=0755 /out/deepseek-asr-openai-adapter ./deepseek-asr-openai-adapter
# A standalone container can use the built-in defaults. Compose mounts the
# user's configuration over this empty document at runtime, never at build time.
RUN printf '{}\n' > config.yaml && mkdir data && chown 10001:10001 data

USER 10001:10001
EXPOSE 8000
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["wget", "-q", "-Y", "off", "-T", "3", "-O", "/dev/null", "http://127.0.0.1:8000/health"]
ENTRYPOINT ["/app/deepseek-asr-openai-adapter"]
CMD ["--listen", "0.0.0.0:8000"]
