package files

import (
	"context"
	"errors"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// maxAccounts is where the question ends, as a domain controller knows the whole domain.
	maxAccounts  = 5000
	accountPage  = 64 << 10 // bytes that one call may return
	normalUsers  = 2        // FILTER_NORMAL_ACCOUNT
	accountLevel = 0        // names only
)

var procNetLocalGroupEnum = windows.NewLazySystemDLL("netapi32.dll").NewProc("NetLocalGroupEnum")

// wellKnownSIDs are accounts that no list has but that access lists often name: everyone, signed-in users and the
// system.
var wellKnownSIDs = []string{"S-1-1-0", "S-1-5-11", "S-1-5-18"}

// Accounts are the users and local groups of this machine, as far as it tells. What cannot be listed is left out.
func Accounts(ctx context.Context) (users, groups []string, err error) {
	var resume uint32
	users = pagedNames(ctx, func(buf **byte, read, total *uint32) error {
		return windows.NetUserEnum(nil, accountLevel, normalUsers, buf, accountPage, read, total, &resume)
	})
	var next uintptr
	groups = pagedNames(ctx, func(buf **byte, read, total *uint32) error {
		status, _, _ := procNetLocalGroupEnum.Call(0, accountLevel, uintptr(unsafe.Pointer(buf)), accountPage,
			uintptr(unsafe.Pointer(read)), uintptr(unsafe.Pointer(total)), uintptr(unsafe.Pointer(&next)))
		if status != 0 {
			return windows.Errno(status)
		}
		return nil
	})
	for _, text := range wellKnownSIDs {
		if name := nameOfSID(text); name != "" && !slices.Contains(groups, name) {
			groups = append(groups, name)
		}
	}
	return users, groups, ctx.Err()
}

// pagedNames collects the names of the pages of a NetApi enumeration at level 0, where an entry is one string.
func pagedNames(ctx context.Context, page func(buf **byte, read, total *uint32) error) (names []string) {
	for ctx.Err() == nil && len(names) < maxAccounts {
		var buf *byte
		var read, total uint32
		err := page(&buf, &read, &total)
		if buf != nil {
			for _, p := range unsafe.Slice((**uint16)(unsafe.Pointer(buf)), read) {
				names = append(names, windows.UTF16PtrToString(p))
			}
			_ = windows.NetApiBufferFree(buf)
		}
		if !errors.Is(err, windows.ERROR_MORE_DATA) || read == 0 {
			break
		}
	}
	return names[:min(len(names), maxAccounts)]
}

// nameOfSID is the name in the language of the system, with its domain, "" if nobody knows one.
func nameOfSID(text string) string {
	sid, err := windows.StringToSid(text)
	if err != nil {
		return ""
	}
	account, domain, _, err := sid.LookupAccount("")
	if err != nil || account == "" || domain == "" {
		return account
	}
	return domain + `\` + account
}
