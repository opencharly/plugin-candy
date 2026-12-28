exec > /seen 2>&1
id ada; getent passwd ada
id games; getent passwd games; id news; getent passwd news
for f in /etc/one /etc/one/two /etc/one/two/content "/usr/local/bin/say it's" /home/ada/.config /home/ada/.config/deep /home/ada/.config/deep/mine /srv/a /srv/a/b /srv/a/b/owned /srv/c /srv/c/dir /home/ada/x /home/ada/x/y /srv/d /srv/readme /srv/tree /srv/heredoc /home/ada/ran /tmp/as-daemon /usr/libexec/charly/service/web /etc/supervisor/conf.d/web.conf; do stat -c '%a %U:%G %F %n' "$f"; done
readlink /srv/d/link
cat /etc/one/two/content "/usr/local/bin/say it's" /srv/heredoc /home/ada/ran
head -c 13 /srv/readme; echo; ls /srv/tree; getcap /srv/capable
printf '%s\n' "$LITERAL"
cat /usr/libexec/charly/service/web /etc/supervisor/conf.d/web.conf /etc/supervisor/conf.d/store.conf
(/usr/bin/supervisord -n >/dev/null 2>&1 & sleep 3; supervisorctl status | awk '{print $1, $2}'; supervisorctl shutdown >/dev/null)
ls /var/lib/apt/lists | wc -l
