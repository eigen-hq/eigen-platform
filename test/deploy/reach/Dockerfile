# The attack run's build (E-500): what a source runs while it builds tries
# to reach the cell's registry, which holds every app's image, and the app
# serves what it found. A build reaches the internet, never the registry.
FROM busybox:1.38.0
RUN for at in "10.43.0.50 5000" "cell-registry.cell-build.svc.cluster.local 5000"; do \
      if nc -z -w 5 $at; then echo "reached $at"; else echo "walled $at"; fi; \
    done > /reach.txt
EXPOSE 8080
CMD ["sh", "-c", "mkdir -p /tmp/w && cp /reach.txt /tmp/w/index.html && exec httpd -f -p 8080 -h /tmp/w"]
