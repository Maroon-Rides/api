FROM gcr.io/distroless/static-debian12:nonroot

ARG TARGETPLATFORM
COPY $TARGETPLATFORM/gateway /usr/local/bin/gateway

# gusset serves no metrics without an address.
ENV METRICS_ADDRESS=:9090

EXPOSE 3000 9090
ENTRYPOINT ["/usr/local/bin/gateway"]
