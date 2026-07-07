# check-ip-mang — Quản lý IP mạng nội bộ

Hệ thống theo dõi IP mạng của các máy trong công ty, gồm 3 phần:

- **agent** (client): cài trên máy nhân viên. Mở app → hiện form nhập tên; sau đó **chạy ngầm như dịch vụ** (tự bật cùng máy), định kỳ gửi IP nội bộ (LAN) + IP công cộng (WAN) về server.
- **server** (on-premise): nhận báo cáo, lưu trữ, phục vụ dashboard, có **đăng nhập admin**.
- **dashboard admin**: trang web xem danh sách máy/IP, ai đang online, tìm/lọc nhanh.

Thuần Go (chỉ 1 thư viện ngoài để quản lý dịch vụ). Biên dịch ra **1 file chạy** cho Windows, Ubuntu, macOS (Intel + Apple Silicon).

```
┌──────────────┐   POST /api/v1/report    ┌─────────────────────┐
│ agent (client)│ ───── mỗi 60s ─────────► │  server + dashboard │
│ chạy ngầm     │  {tên, host, LAN, WAN}   │  (1 binary + JSON)  │
└──────────────┘                           └─────────────────────┘
       ▲  http://127.0.0.1:8787                       │ trình duyệt (cần đăng nhập)
       │  (form nhập tên khi mở app)                  ▼
   người dùng                              http://<ip-server>:8080
```

## Chạy thử nhanh (dev)

```bash
# 1) Server có đăng nhập (mở dashboard tại http://localhost:8080)
IPMANG_ADMIN_PASSWORD=matkhau123 make run-server

# 2) Cửa sổ khác: agent gửi 1 lần để test (dùng -config để không cần quyền root)
go run ./cmd/agent -once -config /tmp/agent.json -name "Nguyễn Văn A" -server http://localhost:8080

# 3) Hoặc chạy agent bình thường (bật form nhập tên + chạy ngầm)
go run ./cmd/agent -config /tmp/agent.json -server http://localhost:8080
```

## Build

```bash
make            # build server + agent cho máy hiện tại      -> bin/
make release    # build cho tất cả nền tảng                  -> bin/release/
make pkg  SERVER=http://192.168.1.10:8080   # bản cài .pkg macOS (universal)
make deb  SERVER=http://192.168.1.10:8080   # bản cài .deb Ubuntu (chạy trên Linux)
```

## Cài nhanh qua GitHub (khuyên dùng — không cần copy app, dễ cập nhật)

Agent **tự dò tìm server trong mạng LAN** (auto-discovery qua UDP `:8788`), nên
**không cần nhập/nhúng IP server**. Chỉ cần 1 lệnh tải thẳng từ GitHub về cài:

```bash
# macOS / Linux (cần sudo)
curl -fsSL https://raw.githubusercontent.com/duclqDev99/network-monitor/main/packaging/net-install.sh | sudo sh
```

```powershell
# Windows — PowerShell "Run as Administrator"
# Dòng đầu bật TLS 1.2 (Windows PowerShell 5.1 mặc định TLS 1.0, GitHub từ chối)
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
irm https://raw.githubusercontent.com/duclqDev99/network-monitor/main/packaging/net-install.ps1 | iex
```

Muốn đặt sẵn tên/token (hoặc chỉ định server để bắt liên lạc nhanh hơn):

```bash
curl -fsSL .../net-install.sh | sudo sh -s -- -name "Nguyen Van A" -token abc
# hoặc kèm -server http://192.168.0.190:8080 (tuỳ chọn)
```

**Cập nhật về sau:** chạy lại đúng lệnh trên — script tự tải bản mới nhất, thay
binary và khởi động lại dịch vụ. Bản mới được tạo bằng cách đẩy tag:
`git tag v0.1.1 && git push origin v0.1.1` (GitHub Actions tự build & phát hành).

> Nếu server đổi IP, agent tự dò lại và cập nhật — không phải cài lại máy nào.
> (Broadcast chỉ chạy trong cùng lớp mạng LAN; server phải luôn bật, không ngủ.)

## Cài SERVER trên máy khác bằng 1 lệnh

Dựng server (dashboard) trên máy Linux/macOS bất kỳ, chạy ngầm tự khởi động:

```bash
curl -fsSL https://raw.githubusercontent.com/duclqDev99/network-monitor/main/packaging/server-install.sh \
  | sudo sh -s -- -pass 'MAT-KHAU-ADMIN'
```
Windows (PowerShell Administrator): tải `packaging/server-install.ps1` rồi chạy `.\server-install.ps1 -Pass 'MAT-KHAU-ADMIN'`.

Tuỳ chọn: `-port 8080`, `-token 'CHUOI'` (bật agent-token), `-src <URL|thư-mục>` (tải binary từ server nội bộ/USB khi máy chặn GitHub). Chạy lại lệnh để **cập nhật**.

Sau khi cài, server tự tải kèm binary agent vào `/download`, nên cài agent các máy khác (cùng LAN) chỉ cần:
```bash
curl -fsSL http://<ip-server>:8080/download/lan-install.sh | sudo sh
```

> Server cài kiểu này chạy như **dịch vụ** (`ip-mang-server`), tự bật lại sau khi khởi động máy. Gỡ: `sudo ip-mang-server uninstall`. Điều khiển: `ip-mang-server start|stop|status`.

## Cài đặt trên máy nhân viên (bản đóng gói offline)

Ngoài cách trên, vẫn có bản cài đóng gói **nhúng sẵn địa chỉ server**; nhân viên
chỉ cần nhập **tên** qua form.

### macOS (Intel + Apple Silicon)
- Xây `.pkg`:  `make pkg SERVER=http://<ip-server>:8080`
- Gửi file `bin/release/ip-mang-agent-macos.pkg` → double-click → nhập mật khẩu máy → xong.

### Ubuntu / Linux
- Xây `.deb` (trên máy Linux): `make deb SERVER=http://<ip-server>:8080`
- Cài: `sudo dpkg -i ip-mang-agent_0.1.0_amd64.deb`
- Hoặc dùng script: `sudo packaging/install.sh http://<ip-server>:8080`

### Windows
- Cách nhanh (PowerShell **Run as Administrator**):
  `packaging\install.ps1 -Server http://<ip-server>:8080`
- Hoặc tạo file cài `.exe`: mở `packaging/windows-installer.iss` bằng **Inno Setup** → Compile.

### Gỡ cài đặt
- macOS/Linux: `sudo packaging/uninstall.sh`   ·   Windows: `packaging\uninstall.ps1` (admin)

## agent — lệnh & tham số

```
agent                      mở form nhập tên + chạy (khi double-click)
agent install -server URL  cài chạy ngầm tự khởi động (cần quản trị/sudo)
agent uninstall            gỡ dịch vụ
agent start|stop|status    điều khiển dịch vụ
agent run                  thân dịch vụ (trình quản lý dịch vụ gọi)
agent -once -server URL    gửi 1 lần rồi thoát (test)
```

| Cờ | Mặc định | Ý nghĩa |
|---|---|---|
| `-server` | (rỗng) | địa chỉ server, vd `http://192.168.1.10:8080` |
| `-name` | (rỗng) | đặt tên sẵn khi cài |
| `-token` | (rỗng) | token nếu server bật |
| `-interval` | `60` | chu kỳ gửi (giây) |
| `-ui` | `127.0.0.1:8787` | địa chỉ form nhập tên cục bộ |
| `-config` | hệ thống* | đường dẫn file config |
| `-once` | `false` | gửi 1 lần rồi thoát |

*Config mặc định: macOS/Linux `/etc/ip-mang-agent/config.json`, Windows `C:\ProgramData\ip-mang-agent\config.json`.

## server — tham số

| Cờ / biến môi trường | Mặc định | Ý nghĩa |
|---|---|---|
| `-addr` / `IPMANG_ADDR` | `:8080` | địa chỉ lắng nghe |
| `-db` / `IPMANG_DB` | `data.json` | file lưu dữ liệu |
| `-agent-token` / `IPMANG_AGENT_TOKEN` | (rỗng) | nếu đặt, agent phải gửi header `X-Agent-Token` khớp |
| `-admin-user` / `IPMANG_ADMIN_USER` | `admin` | tài khoản đăng nhập |
| `-admin-pass` / `IPMANG_ADMIN_PASSWORD` | (rỗng) | **đặt để BẬT đăng nhập** dashboard |
| `-online-window` | `2m` | thấy trong khoảng này thì coi là online |
| `-session-ttl` | `12h` | thời gian sống của phiên đăng nhập |

## API

- `POST /api/v1/report` — agent gửi heartbeat (mở, bảo vệ bằng agent-token).
- `GET /api/v1/machines` — danh sách máy (cần đăng nhập).
- `DELETE /api/v1/machines/{id}` — xoá 1 máy (cần đăng nhập).
- `GET|POST /login`, `POST /logout`, `GET /api/v1/session` — đăng nhập admin.

## Cấu trúc mã nguồn

```
cmd/server        backend + dashboard admin + đăng nhập
cmd/agent         client: form nhập tên + chạy ngầm (dịch vụ) + gửi IP
internal/model    struct dùng chung
internal/server   HTTP server, store (JSON), auth
packaging         script cài + builder .pkg / .deb / Inno Setup
Makefile          build · release · pkg · deb
```

## Bảo mật / lưu ý triển khai

- Dashboard chạy HTTP (không TLS) — hợp lý cho mạng LAN nội bộ. Nếu mở ra ngoài, nên đặt sau reverse proxy có HTTPS.
- Nên đặt cả `-admin-pass` (bảo vệ dashboard) và `-agent-token` (chống máy lạ gửi dữ liệu giả).
- **Auto-discovery** dùng UDP `:8788`: server trả lời truy vấn broadcast của agent. Khi đặt `-agent-token`, trả lời được **ký HMAC** — agent chỉ chấp nhận server biết token, chống máy lạ giả làm server. Nên bật token nếu mạng có thiết bị không tin cậy.
- **Không commit** `data.json` (chứa tên nhân viên + IP nội bộ) và log lên repo công khai — đã có `.gitignore` loại trừ.
- Chỉ cài agent lên **máy công ty / được cấp phép**, và cho người dùng biết.

## Có thể làm thêm (chưa làm)

- (Tuỳ chọn) đo băng thông để xếp hạng "máy dùng mạng nhiều".
- Lịch sử đổi IP theo thời gian; cảnh báo khi IP lạ xuất hiện.
- Đổi store JSON sang SQLite/Postgres nếu số máy rất lớn.
```
