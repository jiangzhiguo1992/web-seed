package account

import (
	"context"
	"errors"
	"testing"
)

type fakeNotifier struct {
	accountID int64
	deletedAt int64
	err       error
}

func (f *fakeNotifier) NotifyDeleted(_ context.Context, accountID int64, deletedAt int64) error {
	f.accountID = accountID
	f.deletedAt = deletedAt
	return f.err
}

func TestNotifyDeletedDelegatesToNotifier(t *testing.T) {
	deletedAt := int64(1763985600)
	n := &fakeNotifier{}
	s := &Service{notifier: n}
	if err := s.NotifyDeleted(context.Background(), 42, deletedAt); err != nil {
		t.Fatal(err)
	}
	if n.accountID != 42 || n.deletedAt != deletedAt {
		t.Fatalf("notifier got (%d, %d)", n.accountID, n.deletedAt)
	}
}

func TestNotifyDeletedPropagatesFailure(t *testing.T) {
	want := errors.New("webhook failed")
	s := &Service{notifier: &fakeNotifier{err: want}}
	if err := s.NotifyDeleted(context.Background(), 42, 1); !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestNotifyDeletedRequiresNotifier(t *testing.T) {
	s := &Service{}
	if err := s.NotifyDeleted(context.Background(), 42, 1); !errors.Is(err, ErrNotifierUnavailable) {
		t.Fatalf("err = %v, want ErrNotifierUnavailable", err)
	}
}

type fakeRepository struct {
	account Account
	err     error
}

func (f *fakeRepository) GetAccount(context.Context, int64) (Account, error) {
	return f.account, f.err
}

func int64Ptr(v int64) *int64 {
	return &v
}

func TestServiceGetReturnsVisibleAccount(t *testing.T) {
	want := Account{ID: 9, Number: "A-9", UserID: int64Ptr(7)}
	s := New(&fakeRepository{account: want}, nil)
	got, err := s.Get(context.Background(), 9)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != want.ID || got.Number != want.Number {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestServiceGetRejectsUnavailableOrForbiddenAccount(t *testing.T) {
	repoErr := errors.New("database unavailable")
	cases := []struct {
		name    string
		account Account
		repoErr error
		ctx     context.Context
		want    error
	}{
		{
			name:    "deleted account is not found",
			account: Account{ID: 1, DeletedAt: int64Ptr(10)},
			ctx:     context.Background(),
			want:    ErrNotFound,
		},
		{
			name:    "repository failure is propagated",
			repoErr: repoErr,
			ctx:     context.Background(),
			want:    repoErr,
		},
		{
			name:    "other user's account is forbidden",
			account: Account{ID: 1, UserID: int64Ptr(7)},
			ctx:     WithActor(context.Background(), Actor{ID: 8}),
			want:    ErrForbidden,
		},
		{
			name:    "account without owner is forbidden to non-admin",
			account: Account{ID: 1},
			ctx:     WithActor(context.Background(), Actor{ID: 7}),
			want:    ErrForbidden,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := New(&fakeRepository{account: tc.account, err: tc.repoErr}, nil)
			if _, err := s.Get(tc.ctx, 1); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestServiceGetAllowsOwnerAndAdmin(t *testing.T) {
	account := Account{ID: 1, UserID: int64Ptr(7)}
	cases := []struct {
		name  string
		actor Actor
	}{
		{name: "owner", actor: Actor{ID: 7}},
		{name: "admin", actor: Actor{ID: 8, Admin: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := New(&fakeRepository{account: account}, nil)
			got, err := s.Get(WithActor(context.Background(), tc.actor), 1)
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != account.ID {
				t.Fatalf("got %+v, want %+v", got, account)
			}
		})
	}
}

func TestActorFromRequiresInjectedActor(t *testing.T) {
	if _, ok := actorFrom(context.Background()); ok {
		t.Fatal("empty context must not contain an actor")
	}
	want := Actor{ID: 7, Admin: true}
	if got, ok := actorFrom(WithActor(context.Background(), want)); !ok || got != want {
		t.Fatalf("actorFrom = (%+v, %v), want (%+v, true)", got, ok, want)
	}
}

func TestErrorCarriesContractCode(t *testing.T) {
	if ErrNotFound.Error() != ErrNotFound.ErrorCode() {
		t.Fatalf("Error() = %q, ErrorCode() = %q", ErrNotFound.Error(), ErrNotFound.ErrorCode())
	}
	if ErrNotFound.ErrorCode() != "plug.errors.account.errors.AccountNotFound" {
		t.Fatalf("ErrorCode() = %q", ErrNotFound.ErrorCode())
	}
}
