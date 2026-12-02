package services

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"sync"
	"sync/atomic"

	"go-microservice/models"
)

var ErrUserNotFound = errors.New("user not found")

type userSnapshot struct {
	lastID int
	users  []models.User
}

type UserService struct {
	writeMu sync.Mutex
	current atomic.Pointer[userSnapshot]
}

func NewUserService() *UserService {
	service := &UserService{}
	service.current.Store(&userSnapshot{users: []models.User{}})
	return service
}

func (s *UserService) List() []models.User {
	return slices.Clone(s.current.Load().users)
}

func (s *UserService) Get(id int) (models.User, error) {
	users := s.current.Load().users
	index, found := findUser(users, id)
	if !found {
		return models.User{}, ErrUserNotFound
	}
	return users[index], nil
}

func (s *UserService) Create(ctx context.Context, user models.User) (models.User, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	current := s.current.Load()
	if current.lastID == math.MaxInt {
		return models.User{}, errors.New("user IDs exhausted")
	}
	user.ID = current.lastID + 1
	user.AvatarKey = ""
	users := make([]models.User, len(current.users)+1)
	copy(users, current.users)
	users[len(users)-1] = user
	return user, s.commit(ctx, userSnapshot{lastID: user.ID, users: users})
}

func (s *UserService) Update(ctx context.Context, id int, user models.User) (models.User, error) {
	return s.update(ctx, id, func(existing *models.User) {
		existing.Name = user.Name
		existing.Email = user.Email
	})
}

func (s *UserService) update(ctx context.Context, id int, apply func(*models.User)) (models.User, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	current := s.current.Load()
	index, found := findUser(current.users, id)
	if !found {
		return models.User{}, ErrUserNotFound
	}
	users := slices.Clone(current.users)
	apply(&users[index])
	return users[index], s.commit(ctx, userSnapshot{lastID: current.lastID, users: users})
}

func (s *UserService) Delete(ctx context.Context, id int) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	current := s.current.Load()
	index, found := findUser(current.users, id)
	if !found {
		return ErrUserNotFound
	}
	users := make([]models.User, len(current.users)-1)
	copy(users, current.users[:index])
	copy(users[index:], current.users[index+1:])
	return s.commit(ctx, userSnapshot{lastID: current.lastID, users: users})
}

func (s *UserService) commit(ctx context.Context, snapshot userSnapshot) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.current.Store(&snapshot)
	return nil
}

func findUser(users []models.User, id int) (int, bool) {
	return slices.BinarySearchFunc(users, id, func(user models.User, target int) int {
		return cmp.Compare(user.ID, target)
	})
}
