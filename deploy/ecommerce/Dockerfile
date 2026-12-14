# One Dockerfile for any service in the ecommerce repo.
# Build it with the ecommerce repo as the context, for example:
#   docker build -f deploy/ecommerce/Dockerfile --build-arg SERVICE=cart -t ecom/cart:dev ../ecommerce

# ---- build stage: compile a static Go binary ----
FROM golang:1.27-alpine AS build
ARG SERVICE
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/app ./services/${SERVICE}

# ---- run stage: a tiny image with just the binary ----
FROM alpine:3.20
RUN adduser -D -u 10001 app
COPY --from=build /out/app /usr/local/bin/app
USER app
ENTRYPOINT ["app"]
