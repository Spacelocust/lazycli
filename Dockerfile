FROM golang:1.25.2-alpine

WORKDIR /usr/src/app

# RUN go mod download &&\
#   go mod verify

ENTRYPOINT [ "./scripts/start.sh" ]
