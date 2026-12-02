# Quản Lý Bệnh Nhân & Thuốc Offline — Phương Án A (Go + Pure-Go SQLite)

Phần mềm quản lý phòng khám chạy **100% Offline**, đóng gói thành **1 file `.exe` duy nhất (~10.7 MB)** không cần cài thêm bất kỳ thư viện hay runtime nào (chạy mượt trên Windows 7/8/10/11, kể cả máy cấu hình cũ RAM 4GB).

## Điểm nổi bật
- **1 file `.exe` độc lập (`ClinicOffline-Go.exe`)**: Copy sang bất kỳ máy tính nào bấm đúp là chạy ngay, tự tạo file database mới (`data/clinic.db`) kèm sẵn:
  - **104 địa danh cũ trước 2025** (63 tỉnh thành cũ + 11 thành phố/huyện Đồng Nai + 30 phường cũ TP Biên Hòa).
  - **43 danh mục thuốc chuẩn hóa** (đã sửa lỗi dư 2 dấu cách & trùng tên).
- **Siêu nhanh & không đơ máy**: Phân trang 50 dòng/trang từ SQLite WAL mode, tìm kiếm tiếng Việt không dấu `< 5ms`.
- **Báo cáo Tổng thuốc Tháng / Cả Năm `< 1ms`**: Dùng bảng tổng hợp tự động `monthly_drug_stats` (cập nhật bằng SQLite Triggers) kết hợp Covering Index cho truy vấn khoảng ngày & tính Phần dư tồn kho (`Nhập - Xuất`).
- **Tích hợp sẵn Import CSV** từ Google Sheet cũ, **Quản lý danh mục thuốc**, **Chụp ảnh bảng PNG không cần mạng** và **Sao lưu Database 1 chạm (`VACUUM INTO`)**.

## Tải file chạy ngay (`.exe`)
Xem mục **Releases** bên phải (hoặc tải trực tiếp file `ClinicOffline-Go.exe` trong bản phát hành mới nhất), lưu vào một thư mục riêng (ví dụ `D:\PhongKham\`) rồi bấm đúp để chạy.

> Xem hướng dẫn sử dụng chi tiết, dễ hiểu tại [HUONG_DAN_SU_DUNG.md](HUONG_DAN_SU_DUNG.md).

## Tự biên dịch từ mã nguồn (Dành cho lập trình viên)
```powershell
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go build -ldflags="-s -w" -o ClinicOffline-Go.exe .
```

### Tùy chọn chạy nâng cao
- Chạy bình thường (tự mở giao diện Offline): `ClinicOffline-Go.exe`
- Chia sẻ cho máy khác trong cùng mạng LAN phòng khám: `ClinicOffline-Go.exe --lan --port 18420`
- Chạy kiểm thử tự động trên DB mới: `ClinicOffline-Go.exe --smoke-test --db test.db`
