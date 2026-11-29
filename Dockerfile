# Stage 1: build the static SvelteKit frontend.
FROM node:24-alpine AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# Stage 2: build a static Go binary.
FROM golang:1.27-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /rerack .

# Stage 3: distroless runtime with only the binary and the built frontend.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=backend /rerack /rerack
COPY --from=frontend /src/frontend/build /static
ENV STATIC_DIR=/static
EXPOSE 2463
ENTRYPOINT ["/rerack"]
