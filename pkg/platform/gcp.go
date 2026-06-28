package platform

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	compute "cloud.google.com/go/compute/apiv1"
	"cloud.google.com/go/compute/apiv1/computepb"
	"github.com/hchenxa/microshift-installer/pkg/state"
	"github.com/hchenxa/microshift-installer/pkg/types"
	"google.golang.org/api/dns/v1"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/proto"
)

type gcpPlatform struct{}

func (p *gcpPlatform) Name() string    { return "gcp" }
func (p *gcpPlatform) SSHUser() string { return "rhel" }

// gcpClients holds initialised GCP service clients.
type gcpClients struct {
	instances *compute.InstancesClient
	networks  *compute.NetworksClient
	subnets   *compute.SubnetworksClient
	routers   *compute.RoutersClient
	firewalls *compute.FirewallsClient
	dnsSvc    *dns.Service
	project   string
	region    string
	zone      string
	dnsZone   string
}

func newGCPClient(ctx context.Context, cfg *types.InstallConfig) (*gcpClients, error) {
	gcp := cfg.Platform.GCP
	opts := []option.ClientOption{}
	if gcp.CredentialsPath != "" {
		opts = append(opts, option.WithCredentialsFile(gcp.CredentialsPath))
	}

	instClient, err := compute.NewInstancesRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("compute instances client: %w", err)
	}
	netClient, err := compute.NewNetworksRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("compute networks client: %w", err)
	}
	subClient, err := compute.NewSubnetworksRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("compute subnetworks client: %w", err)
	}
	routerClient, err := compute.NewRoutersRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("compute routers client: %w", err)
	}
	fwClient, err := compute.NewFirewallsRESTClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("compute firewalls client: %w", err)
	}
	dnsService, err := dns.NewService(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("dns service: %w", err)
	}

	return &gcpClients{
		instances: instClient,
		networks:  netClient,
		subnets:   subClient,
		routers:   routerClient,
		firewalls: fwClient,
		dnsSvc:    dnsService,
		project:   gcp.Project,
		region:    gcp.Region,
		zone:      gcp.Zone,
		dnsZone:   cfg.Platform.GCP.DNSZoneName,
	}, nil
}

// ────────────────────────────────────────────────────────────────────────────
//  CREATE
// ────────────────────────────────────────────────────────────────────────────

func (p *gcpPlatform) Create(ctx context.Context, cfg *types.InstallConfig, st *state.State) (*ClusterInfo, error) {
	client, err := newGCPClient(ctx, cfg)
	if err != nil {
		return nil, err
	}
	cid := cfg.Metadata.Name

	// ═══════════════════════════════════════════════════════════════════════
	// 1. VPC Network
	// ═══════════════════════════════════════════════════════════════════════
	netReq := &computepb.InsertNetworkRequest{
		Project: client.project,
		NetworkResource: &computepb.Network{
			Name:                  proto.String(cid + "-vpc"),
			AutoCreateSubnetworks: proto.Bool(false),
		},
	}
	netOp, err := client.networks.Insert(ctx, netReq)
	if err != nil {
		return nil, fmt.Errorf("create vpc network: %w", err)
	}
	if err := netOp.Wait(ctx); err != nil {
		return nil, fmt.Errorf("wait vpc network: %w", err)
	}
	net, err := client.networks.Get(ctx, &computepb.GetNetworkRequest{
		Project: client.project,
		Network: cid + "-vpc",
	})
	if err != nil {
		return nil, fmt.Errorf("get vpc network: %w", err)
	}
	networkURL := proto.String(net.GetSelfLink())
	st.Add(state.Resource{Name: "vpc", Type: "gcp_compute_network", Provider: "gcp", ID: net.GetName()})

	// ═══════════════════════════════════════════════════════════════════════
	// 2. Subnet
	// ═══════════════════════════════════════════════════════════════════════
	subReq := &computepb.InsertSubnetworkRequest{
		Project: client.project,
		Region:  client.region,
		SubnetworkResource: &computepb.Subnetwork{
			Name:        proto.String(cid + "-public-subnet"),
			Network:     networkURL,
			IpCidrRange: proto.String(cfg.Network.PublicSubnetCIDR),
			Region:      proto.String(client.region),
		},
	}
	subOp, err := client.subnets.Insert(ctx, subReq)
	if err != nil {
		return nil, fmt.Errorf("create subnet: %w", err)
	}
	if err := subOp.Wait(ctx); err != nil {
		return nil, fmt.Errorf("wait subnet: %w", err)
	}
	sub, _ := client.subnets.Get(ctx, &computepb.GetSubnetworkRequest{
		Project:    client.project,
		Region:     client.region,
		Subnetwork: cid + "-public-subnet",
	})
	st.Add(state.Resource{Name: "subnet", Type: "gcp_compute_subnetwork", Provider: "gcp", ID: sub.GetSelfLink()})

	// ═══════════════════════════════════════════════════════════════════════
	// 3. Cloud Router + NAT
	// ═══════════════════════════════════════════════════════════════════════
	routerReq := &computepb.InsertRouterRequest{
		Project: client.project,
		Region:  client.region,
		RouterResource: &computepb.Router{
			Name:    proto.String(cid + "-nat-router"),
			Network: networkURL,
			Nats: []*computepb.RouterNat{{
				Name:                          proto.String(cid + "-nat"),
				NatIpAllocateOption:           proto.String("AUTO_ONLY"),
				SourceSubnetworkIpRangesToNat: proto.String("ALL_SUBNETWORKS_ALL_IP_RANGES"),
			}},
		},
	}
	routerOp, err := client.routers.Insert(ctx, routerReq)
	if err != nil {
		return nil, fmt.Errorf("create router/nat: %w", err)
	}
	if err := routerOp.Wait(ctx); err != nil {
		return nil, fmt.Errorf("wait router: %w", err)
	}
	st.Add(state.Resource{Name: "router", Type: "gcp_compute_router", Provider: "gcp", ID: cid + "-nat-router"})

	// ═══════════════════════════════════════════════════════════════════════
	// 4. Firewall Rules
	// ═══════════════════════════════════════════════════════════════════════
	fwRules := []*computepb.Firewall{
		{
			Name:         proto.String(cid + "-allow-ssh"),
			Network:      networkURL,
			Allowed:      []*computepb.Allowed{{IPProtocol: proto.String("tcp"), Ports: []string{"22"}}},
			SourceRanges: []string{"0.0.0.0/0"},
			TargetTags:   []string{cid + "-microshift"},
		},
		{
			Name:         proto.String(cid + "-allow-api"),
			Network:      networkURL,
			Allowed:      []*computepb.Allowed{{IPProtocol: proto.String("tcp"), Ports: []string{"6443"}}},
			SourceRanges: []string{"0.0.0.0/0"},
			TargetTags:   []string{cid + "-microshift"},
		},
		{
			Name:    proto.String(cid + "-allow-internal"),
			Network: networkURL,
			Allowed: []*computepb.Allowed{
				{IPProtocol: proto.String("tcp"), Ports: []string{"1-65535"}},
				{IPProtocol: proto.String("udp"), Ports: []string{"1-65535"}},
				{IPProtocol: proto.String("icmp")},
			},
			SourceRanges: []string{cfg.Network.PublicSubnetCIDR},
		},
	}
	for _, fw := range fwRules {
		fwOp, err := client.firewalls.Insert(ctx, &computepb.InsertFirewallRequest{
			Project:          client.project,
			FirewallResource: fw,
		})
		if err != nil {
			return nil, fmt.Errorf("create firewall %s: %w", fw.GetName(), err)
		}
		if err := fwOp.Wait(ctx); err != nil {
			return nil, fmt.Errorf("wait firewall %s: %w", fw.GetName(), err)
		}
		st.Add(state.Resource{Name: "firewall-" + fw.GetName(), Type: "gcp_compute_firewall", Provider: "gcp", ID: fw.GetName()})
	}

	// ═══════════════════════════════════════════════════════════════════════
	// 5. Compute Instance
	// ═══════════════════════════════════════════════════════════════════════
	userData, err := renderCloudInit(cloudInitParams{
		PullSecretB64: base64.StdEncoding.EncodeToString([]byte(cfg.PullSecret)),
		NodeName:      cid,
		BaseDomain:    cfg.BaseDomain,
		OCPVersion:    cfg.OCPVersion,
		RHSMUser:      cfg.RHSM.Username,
		RHSMPassword:  cfg.RHSM.Password,
		SSHUser:       "rhel",
	})
	if err != nil {
		return nil, fmt.Errorf("render cloud-init: %w", err)
	}

	sshKeyEntry := fmt.Sprintf("rhel:%s", cfg.SSHKey)

	instReq := &computepb.InsertInstanceRequest{
		Project: client.project,
		Zone:    client.zone,
		InstanceResource: &computepb.Instance{
			Name:        proto.String(cid + "-microshift"),
			MachineType: proto.String(fmt.Sprintf("zones/%s/machineTypes/%s", client.zone, cfg.Platform.GCP.MachineType)),
			Tags:        &computepb.Tags{Items: []string{cid + "-microshift"}},
			Disks: []*computepb.AttachedDisk{{
				Boot:       proto.Bool(true),
				AutoDelete: proto.Bool(true),
				InitializeParams: &computepb.AttachedDiskInitializeParams{
					SourceImage: proto.String("projects/rhel-cloud/global/images/family/rhel-9"),
					DiskSizeGb:  proto.Int64(int64(cfg.Platform.GCP.BootDiskSizeGB)),
				},
			}},
			NetworkInterfaces: []*computepb.NetworkInterface{{
				Subnetwork: proto.String(sub.GetSelfLink()),
				AccessConfigs: []*computepb.AccessConfig{
					{Name: proto.String("external-nat")},
				},
			}},
			Metadata: &computepb.Metadata{
				Items: []*computepb.Items{
					{Key: proto.String("user-data"), Value: proto.String(userData)},
					{Key: proto.String("ssh-keys"), Value: proto.String(sshKeyEntry)},
				},
			},
			ServiceAccounts: []*computepb.ServiceAccount{{
				Email:  proto.String("default"),
				Scopes: []string{"cloud-platform"},
			}},
		},
	}
	instOp, err := client.instances.Insert(ctx, instReq)
	if err != nil {
		return nil, fmt.Errorf("create instance: %w", err)
	}
	if err := instOp.Wait(ctx); err != nil {
		return nil, fmt.Errorf("wait instance: %w", err)
	}
	st.Add(state.Resource{Name: "microshift_node", Type: "gcp_compute_instance", Provider: "gcp", ID: cid + "-microshift"})

	// Get public IP
	inst, err := client.instances.Get(ctx, &computepb.GetInstanceRequest{
		Project:  client.project,
		Zone:     client.zone,
		Instance: cid + "-microshift",
	})
	if err != nil {
		return nil, fmt.Errorf("get instance: %w", err)
	}
	publicIP := ""
	if len(inst.GetNetworkInterfaces()) > 0 {
		acs := inst.GetNetworkInterfaces()[0].GetAccessConfigs()
		if len(acs) > 0 {
			publicIP = acs[0].GetNatIP()
		}
	}
	if publicIP == "" {
		return nil, fmt.Errorf("instance has no public IP assigned")
	}

	// ═══════════════════════════════════════════════════════════════════════
	// 6. DNS A Record (Cloud DNS)
	// ═══════════════════════════════════════════════════════════════════════
	var fqdn string
	if client.dnsZone != "" {
		mz, err := client.dnsSvc.ManagedZones.Get(client.project, client.dnsZone).Do()
		if err != nil {
			return nil, fmt.Errorf("get managed zone: %w", err)
		}
		dnsSuffix := strings.TrimSuffix(mz.DnsName, ".")
		fqdn = cid + "." + dnsSuffix

		_, err = client.dnsSvc.ResourceRecordSets.Create(client.project, client.dnsZone, &dns.ResourceRecordSet{
			Name:    fqdn + ".",
			Type:    "A",
			Ttl:     300,
			Rrdatas: []string{publicIP},
		}).Do()
		if err != nil {
			return nil, fmt.Errorf("create dns record: %w", err)
		}
		st.Add(state.Resource{Name: "dns_record", Type: "gcp_dns_record_set", Provider: "gcp", ID: fqdn})
	}

	sshKey := cfg.SSHPrivateKeyPath
	if sshKey == "" {
		sshKey = "~/.ssh/id_rsa"
	}

	return &ClusterInfo{
		NodePublicIP:  publicIP,
		SSHCommand:    fmt.Sprintf("ssh -i %s rhel@%s", sshKey, publicIP),
		KubeconfigCmd: fmt.Sprintf("ssh -i %s rhel@%s sudo cat /var/lib/microshift/resources/kubeadmin/%s.%s/kubeconfig", sshKey, publicIP, cid, cfg.BaseDomain),
	}, nil
}

// ────────────────────────────────────────────────────────────────────────────
//  DESTROY
// ────────────────────────────────────────────────────────────────────────────

func (p *gcpPlatform) Destroy(ctx context.Context, st *state.State) error {
	// Build clients from minimal info extracted from state.
	project := ""
	region := ""
	zone := ""
	dnsZone := ""

	for _, r := range st.All() {
		switch r.Type {
		case "gcp_dns_record_set":
			dnsZone = "existing"
		case "gcp_compute_network":
			project = "default"
		case "gcp_compute_instance":
			project = "default"
		}
	}
	if project == "" {
		project = "default"
	}
	if zone == "" {
		zone = "us-central1-a"
	}
	if region == "" {
		region = "us-central1"
	}

	cfg := &types.InstallConfig{
		Platform: types.Platform{
			GCP: &types.GCPPlatform{
				Project:     project,
				Zone:        zone,
				Region:      region,
				DNSZoneName: dnsZone,
			},
		},
	}
	client, err := newGCPClient(ctx, cfg)
	if err != nil {
		return err
	}

	resources := st.All()
	for _, r := range resources {
		switch r.Type {
		case "gcp_dns_record_set":
			_, _ = client.dnsSvc.ResourceRecordSets.Delete(client.project, client.dnsZone, r.ID+".", "A").Do()

		case "gcp_compute_instance":
			op, err := client.instances.Delete(ctx, &computepb.DeleteInstanceRequest{
				Project:  client.project,
				Zone:     client.zone,
				Instance: r.ID,
			})
			if err == nil {
				_ = op.Wait(ctx)
			}

		case "gcp_compute_firewall":
			op, err := client.firewalls.Delete(ctx, &computepb.DeleteFirewallRequest{
				Project:  client.project,
				Firewall: r.ID,
			})
			if err == nil {
				_ = op.Wait(ctx)
			}

		case "gcp_compute_router":
			op, err := client.routers.Delete(ctx, &computepb.DeleteRouterRequest{
				Project: client.project,
				Region:  client.region,
				Router:  r.ID,
			})
			if err == nil {
				_ = op.Wait(ctx)
			}

		case "gcp_compute_subnetwork":
			// Extract subnet name from self-link
			parts := strings.Split(r.ID, "/")
			name := parts[len(parts)-1]
			op, err := client.subnets.Delete(ctx, &computepb.DeleteSubnetworkRequest{
				Project:    client.project,
				Region:     client.region,
				Subnetwork: name,
			})
			if err == nil {
				_ = op.Wait(ctx)
			}

		case "gcp_compute_network":
			op, err := client.networks.Delete(ctx, &computepb.DeleteNetworkRequest{
				Project: client.project,
				Network: r.ID,
			})
			if err == nil {
				_ = op.Wait(ctx)
			}
		}
	}
	return nil
}
