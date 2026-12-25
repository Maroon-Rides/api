FROM gcr.io/distroless/static-debian12:nonroot

ARG TARGETPLATFORM
COPY $TARGETPLATFORM/requester /usr/local/bin/requester

# gusset serves no metrics without an address.
ENV METRICS_ADDRESS=:9090

EXPOSE 9090
ENTRYPOINT ["/usr/local/bin/requester"]
