from golang:alpine
RUN apk update
RUN apk add git gcc musl-dev bash python3
WORKDIR /go/src/github.com/homedepot/ScriptPortal
COPY . .
RUN ./build.sh
RUN ./install.sh
RUN addgroup -S scriptportal && adduser -S -G scriptportal scriptportal
USER scriptportal
EXPOSE 8080
CMD ["ScriptPortal", "-p", "8080"]
