FROM alpine:3.24

RUN apk add --no-cache git git-daemon apache2 apache2-utils openssh-server bash tini \
    && addgroup -S git \
    && adduser -S -G git -s /usr/libexec/git-core/git-shell git \
    && passwd -d git \
    && mkdir -p /srv/git /run/sshd /etc/ssh/authorized_keys /var/www \
    && rm -f /etc/ssh/ssh_host_* \
    && echo ok > /var/www/healthz \
    && git init -b main /tmp/seed \
    && echo '# Acceptance test repository' > /tmp/seed/README.md \
    && git -C /tmp/seed add README.md \
    && git -C /tmp/seed -c user.name=Test -c user.email=test@example.invalid commit -m Initialize \
    && git clone --bare /tmp/seed /srv/git/terraform-acceptance.git \
    && chown -R git:git /srv/git \
    && rm -rf /tmp/seed

COPY apache.conf /etc/apache2/git.conf
COPY ssh/sshd_config /etc/ssh/sshd_config
COPY start-git.sh /usr/local/bin/start-git
RUN chmod +x /usr/local/bin/start-git
ENTRYPOINT ["/sbin/tini", "-g", "--", "/usr/local/bin/start-git"]
