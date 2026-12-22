package proxmox

import (
	"context"
	"testing"

	"github.com/h2non/gock"
	"github.com/stretchr/testify/assert"

	"github.com/luthermonson/go-proxmox/tests/mocks"
)

// Tests for behaviour that exists only in this fork. If one of these breaks
// after an upstream sync, a fork-only fix was lost in the merge.

func TestFork_SDNVNetsWithPending(t *testing.T) {
	// No mocks.On: its /cluster/sdn/vnets fixture ignores the query string and
	// would answer first.
	defer mocks.Off()
	gock.New(mockConfig.URI).Get("^/cluster/sdn/vnets$").MatchParam("pending", "^1$").Reply(200).JSON(`{"data":[
		{"vnet":"v1","type":"vnet","zone":"z","tag":70000,"vlanaware":1,"isolate-ports":1,"digest":"abc"},
		{"vnet":"v2","type":"vnet","zone":"z","state":"new","pending":{"tag":5}}]}`)

	vnets, err := (&Cluster{client: mockClient()}).SDNVNetsWithPending(context.Background())
	assert.NoError(t, err)
	assert.Len(t, vnets, 2)
	assert.Equal(t, uint32(70000), vnets[0].Tag)
	assert.Equal(t, "abc", vnets[0].Digest)
	assert.True(t, bool(vnets[0].IsolatePorts))
	assert.Empty(t, vnets[0].State)
	assert.Equal(t, "new", vnets[1].State)
	assert.Equal(t, map[string]any{"tag": float64(5)}, vnets[1].Pending)
	assert.NotNil(t, vnets[1].client)
}

func TestFork_UpdateSDNVNet(t *testing.T) {
	for name, tc := range map[string]struct {
		vlanAware int
		body      string
	}{
		"not vlan aware deletes the key": {0, `{"zone":"z","tag":7,"digest":"abc","delete":["vlanaware"]}`},
		"vlan aware":                     {1, `{"zone":"z","tag":7,"digest":"abc","vlanaware":1}`},
	} {
		t.Run(name, func(t *testing.T) {
			mocks.On(mockConfig)
			defer mocks.Off()
			// name and type are not updatable, so they must not be sent
			m := gock.New(mockConfig.URI).Put("^/cluster/sdn/vnets/forkvnet$").JSON(tc.body).
				Reply(200).JSON(`{"data":null}`)

			vnet := &VNet{Name: "forkvnet", Type: "vnet", Zone: "z", Tag: 7, Digest: "abc", VlanAware: tc.vlanAware}
			assert.NoError(t, (&Cluster{client: mockClient()}).UpdateSDNVNet(context.Background(), vnet))
			assert.True(t, m.Done())
			assert.Equal(t, "forkvnet", vnet.Name)
		})
	}
}

func TestFork_StorageBackups(t *testing.T) {
	mocks.On(mockConfig)
	defer mocks.Off()
	const path = "^/nodes/node1/storage/forkstore/content"
	const volid = "forkstore:backup/a.vma.zst"
	body := `{"data":[{"volid":"` + volid + `","ctime":1,"vmid":101,"protected":1,"verification":{"state":"ok","upid":"U"}}]}`
	gock.New(mockConfig.URI).Get(path+"$").MatchParams(map[string]string{"content": "backup", "vmid": "101"}).Reply(200).JSON(body)
	gock.New(mockConfig.URI).Get(path+"$").MatchParam("content", "backup").Reply(200).JSON(body)
	on := gock.New(mockConfig.URI).Put(path + "/" + volid + "$").JSON(`{"protected":"1"}`).
		Reply(200).JSON(`{"data":null}`)
	off := gock.New(mockConfig.URI).Put(path + "/" + volid + "$").JSON(`{"protected":"0"}`).
		Reply(200).JSON(`{"data":null}`)

	ctx := context.Background()
	s := &Storage{client: mockClient(), Node: "node1", Name: "forkstore"}

	forVM, err := s.GetBackupsForVM(ctx, 101)
	assert.NoError(t, err)
	all, err := s.GetBackups(ctx)
	assert.NoError(t, err)
	for _, got := range [][]*StorageContent{forVM, all} {
		assert.Len(t, got, 1)
		assert.True(t, bool(got[0].Protection))
		assert.Equal(t, "ok", got[0].Verification.State)
	}

	for _, protect := range []bool{true, false} {
		ok, err := s.ChangeProtection(ctx, protect, volid)
		assert.NoError(t, err)
		assert.True(t, ok)
	}
	assert.True(t, on.Done())
	assert.True(t, off.Done())
}

func TestFork_RegenerateCloudInitImage(t *testing.T) {
	mocks.On(mockConfig)
	defer mocks.Off()
	m := gock.New(mockConfig.URI).Put("^/nodes/node1/qemu/9901/cloudinit$").
		Reply(200).JSON(`{"data":null}`)

	vm := &VirtualMachine{client: mockClient(), Node: "node1", VMID: 9901}
	assert.NoError(t, vm.RegenerateCloudInitImage(context.Background()))
	assert.True(t, m.Done())
}
