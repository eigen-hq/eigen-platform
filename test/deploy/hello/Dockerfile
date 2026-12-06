# A tiny app the deploy test builds from Git (test/e2e/deploys_test.go).
FROM busybox:1.37.0
COPY index.html /www/index.html
EXPOSE 8080
CMD ["httpd", "-f", "-p", "8080", "-h", "/www"]
