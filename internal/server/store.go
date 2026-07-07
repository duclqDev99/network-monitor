package server

import (
	"encoding/json"
	"os"
	"sort"
	"sync"
	"time"

	"check-ip-mang/internal/model"
)

// Store lưu danh sách máy trong bộ nhớ và ghi ra 1 file JSON.
// Quy mô công ty (vài chục đến vài trăm máy) thì cách này thừa sức và
// không cần phụ thuộc ngoài. Có thể thay bằng SQLite/Postgres sau này.
type Store struct {
	mu       sync.RWMutex
	path     string
	machines map[string]*model.Machine
}

// NewStore mở (hoặc tạo mới) file dữ liệu.
func NewStore(path string) (*Store, error) {
	s := &Store{path: path, machines: make(map[string]*model.Machine)}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // file chưa tồn tại -> bắt đầu rỗng
		}
		return err
	}
	var list []*model.Machine
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	for _, m := range list {
		s.machines[m.MachineID] = m
	}
	return nil
}

// save ghi toàn bộ dữ liệu ra file một cách an toàn (ghi tạm rồi đổi tên).
// Người gọi phải đang giữ lock.
func (s *Store) save() error {
	list := make([]*model.Machine, 0, len(s.machines))
	for _, m := range s.machines {
		list = append(list, m)
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Upsert thêm mới hoặc cập nhật một máy từ report của agent.
func (s *Store) Upsert(r model.Report, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.machines[r.MachineID]
	if !ok {
		m = &model.Machine{FirstSeen: now}
		s.machines[r.MachineID] = m
	}
	m.Report = r
	m.LastSeen = now
	return s.save()
}

// List trả về danh sách máy, đã tính online/offline và sắp xếp
// (máy online trước, rồi theo thời gian thấy gần nhất).
func (s *Store) List(onlineWindow time.Duration, now time.Time) []*model.Machine {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]*model.Machine, 0, len(s.machines))
	for _, m := range s.machines {
		cp := *m
		cp.Online = now.Sub(m.LastSeen) <= onlineWindow
		list = append(list, &cp)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Online != list[j].Online {
			return list[i].Online // online lên đầu
		}
		return list[i].LastSeen.After(list[j].LastSeen)
	})
	return list
}

// Delete xoá một máy khỏi danh sách.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.machines, id)
	return s.save()
}
