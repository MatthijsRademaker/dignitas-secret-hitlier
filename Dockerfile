# Build a static, self-contained binary (static assets are embedded).
FROM golang:1.22-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/secret-personas .

FROM alpine:3.20
RUN adduser -D app
COPY --from=build /app/secret-personas /usr/local/bin/secret-personas
ENV ADDR=:8080
EXPOSE 8080
USER app
ENTRYPOINT ["secret-personas"]
