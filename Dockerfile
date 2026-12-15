FROM golang:1.27-alpine AS build
WORKDIR /src

COPY backend/go.mod ./
RUN go mod download

COPY backend/ ./
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /tostaboard .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /tostaboard /tostaboard
COPY frontend/ /frontend/
USER 65534:65534
EXPOSE 8082
ENTRYPOINT [ "/tostaboard" ]