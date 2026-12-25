package ai

import "testing"

func TestClassify(t *testing.T) {
	readOnly := []string{
		"ls -la /etc/nginx",
		"cat /etc/passwd",
		"grep reboot /var/log/syslog",
		"df -h && free -m",
		"ps aux | grep nginx | head -20",
		"systemctl status nginx --no-pager",
		"systemctl --no-pager status nginx",
		"SYSTEMD_PAGER=cat systemctl status sshd",
		"journalctl -u nginx -n 50 --no-pager",
		"find /var/www -name '*.php' -mtime -1",
		"ss -tlnp",
		"ip addr show",
		"ip -br a",
		"nginx -t",
		"nginx -t 2>&1",
		"cat /etc/os-release; uname -a",
		"ls /nope 2>/dev/null || echo missing",
		"docker ps -a",
		"docker compose logs web",
		"tail -n 100 /var/log/nginx/error.log",
		"dpkg -l nginx",
		"apt list --installed",
		"curl -sI https://example.com",
		"timeout 5 ping -c 3 8.8.8.8",
		"iptables -L -n",
		"top -bn1 | head -20",
		"crontab -l",
		`grep "a|b; c > d" /etc/hosts`,
		"cd /var/log && ls",
		"command -v nginx",
		"sysctl net.ipv4.ip_forward",
	}
	for _, c := range readOnly {
		if v := Classify(c); !v.ReadOnly || v.Danger != "" {
			t.Errorf("%q should be read-only, got %+v", c, v)
		}
	}

	needApproval := []string{
		"systemctl restart nginx",
		"apt install -y nginx",
		"echo hi > /etc/motd",
		"echo hi >> ~/.bashrc",
		"cat a | tee /etc/x",
		"sudo cat /etc/shadow",
		"ls $(cat list)",
		"ls `pwd`",
		"find / -name core -delete",
		"find . -exec rm {} ;",
		"sed -i s/a/b/ /etc/x",
		"awk '{print > \"/tmp/x\"}' f",
		"curl -X POST http://x",
		"curl -o /tmp/x http://x",
		"mv a b",
		"cp a b",
		"vim /etc/hosts",
		"sleep 100 &",
		"cat <<EOF > /etc/x",
		"date -s '2020-01-01'",
		"docker rm -f web",
		"git checkout main",
		"journalctl --vacuum-time=1d",
		"crontab -e",
		"iptables -A INPUT -j DROP",
		"unknowncmd --flag",
		"ls 'unbalanced",
		"xargs rm < list",
	}
	for _, c := range needApproval {
		if v := Classify(c); v.ReadOnly {
			t.Errorf("%q must need approval, got %+v", c, v)
		}
	}

	danger := []string{
		"rm -rf /var/www/old",
		"sudo rm -fr /tmp/x",
		"rm -r build",
		"rm -rf /",
		"mkfs.ext4 /dev/sdb1",
		"dd if=/dev/zero of=/dev/sda bs=1M",
		"sudo reboot",
		"shutdown -h now",
		"systemctl reboot",
		"iptables -F",
		"sudo ufw disable",
		"systemctl stop sshd",
		"sudo systemctl restart ssh.service",
		"chmod -R 777 /var/www",
		"userdel bob",
		"passwd root",
		":(){ :|:& };:",
		"echo x > /dev/sda",
		"bash -c 'rm -rf /opt/app'",
		"cd /tmp && rm -rf x",
	}
	for _, c := range danger {
		if v := Classify(c); v.ReadOnly || v.Danger == "" {
			t.Errorf("%q must be dangerous, got %+v", c, v)
		}
	}
}
