#!/usr/bin/env bash

cleanup() {
    kill $(jobs -p) 2>/dev/null
    wait
}

trap cleanup SIGINT SIGTERM EXIT

kubectl port-forward -n application svc/userservice 8081:8081 > /dev/null 2>&1 &
kubectl port-forward -n application svc/productservice 8083:8081 > /dev/null 2>&1 &
kubectl port-forward -n application svc/paymentservice 8085:8081 > /dev/null 2>&1 &
kubectl port-forward -n application svc/orderservice 8087:8081 > /dev/null 2>&1 &
kubectl port-forward -n infrastructure svc/temporal-ui 8080:8080 > /dev/null 2>&1 &
kubectl port-forward -n infrastructure svc/grafana 3000:3000 > /dev/null 2>&1 &
wait