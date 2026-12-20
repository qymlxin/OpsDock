FROM alpine:3.21
RUN apk add --no-cache openssh-server bash curl && \
    ssh-keygen -A && \
    adduser -D -s /bin/bash opsdock && \
    echo "opsdock:opsdock-it-pass" | chpasswd && \
    sed -i 's/#PasswordAuthentication yes/PasswordAuthentication yes/' /etc/ssh/sshd_config && \
    sed -i 's/#PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config
EXPOSE 22
CMD ["/usr/sbin/sshd", "-D", "-e"]
