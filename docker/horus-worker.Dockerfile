# The image of horus-worker for the stack of compose.yaml (ADR 0047). It holds
# the same Go program as docker/horus.Dockerfile, and the speech setup of the
# container: Python 3.12, FFmpeg and the speech venv with the pinned packages
# of speechsetup.Packages. horus-api keeps the small image of
# docker/horus.Dockerfile, because it never runs Python (ADR 0025).
#
# The speech folder of the container is /var/lib/horus/speech (HORUS_SPEECH_DIR
# in compose.yaml). The venv is in venv/ there. The user horus owns the folder,
# so that the speak service writes worker.py into it before each start. The
# model files are not in the image: horus stack-mounts mounts models/ of the
# speech folder of the host at /var/lib/horus/speech/models.
#
# The packages onnxruntime and ctranslate2 publish wheels for glibc, so the
# runtime stage is Debian, not Alpine. The speech worker runs on the CPU.
#
#   docker compose build horus-worker

FROM golang:1.27.3-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG HORUS_VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/hieplam/horus/internal/version.Version=${HORUS_VERSION}" -o /out/horus ./cmd/horus

FROM python:3.12-slim-bookworm
# ffmpeg also gives ffprobe. ca-certificates: install_workflow downloads over HTTPS.
RUN apt-get update \
 && apt-get install -y --no-install-recommends ffmpeg ca-certificates tzdata \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --create-home --uid 10001 --shell /usr/sbin/nologin horus \
 && mkdir -p /var/lib/horus/speech \
 && chown -R horus:horus /home/horus /var/lib/horus
COPY --from=build /out/horus /usr/local/bin/horus
USER horus
# Keep these versions the same as speechsetup.Packages (a test compares them).
RUN python -m venv /var/lib/horus/speech/venv \
 && /var/lib/horus/speech/venv/bin/pip install --no-cache-dir "vieneu==3.8.7" "faster-whisper==1.2.1"
WORKDIR /home/horus
ENV HORUS_AUTOSTART=0 \
    HORUS_SPEECH_DIR=/var/lib/horus/speech
CMD ["horus", "worker"]
