package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"text/template"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	awsec2 "github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/route53"
	r53types "github.com/aws/aws-sdk-go-v2/service/route53/types"
	"github.com/hchenxa/microshift-installer/pkg/state"
	"github.com/hchenxa/microshift-installer/pkg/types"
)

type awsPlatform struct{}

func (p *awsPlatform) Name() string    { return "aws" }
func (p *awsPlatform) SSHUser() string { return "ec2-user" }

// ────────────────────────────────────────────────────────────────────────────
//  Cloud-init template (rendered at install time, consumed as EC2 user-data)
// ────────────────────────────────────────────────────────────────────────────

const cloudInitTemplate = `#!/usr/bin/env bash
set -euxo pipefail

echo "{{.PullSecretB64}}" | base64 -d > /tmp/openshift-pull-secret
sudo yum -y update
hostnamectl hostname {{.NodeName}}.{{.BaseDomain}}

sudo subscription-manager unregister || true
sudo subscription-manager register --username {{.RHSMUser}} --password {{.RHSMPassword}}
subscription-manager config --rhsm.manage_repos=1
sudo subscription-manager refresh
sudo subscription-manager repos --enable rhocp-{{.OCPVersion}}-for-rhel-9-$(uname -m)-rpms --enable fast-datapath-for-rhel-9-$(uname -m)-rpms

sudo dnf install -y microshift
sudo cp /tmp/openshift-pull-secret /etc/crio/openshift-pull-secret
sudo chown root:root /etc/crio/openshift-pull-secret
sudo chmod 600 /etc/crio/openshift-pull-secret

sudo cp /etc/microshift/config.yaml.default /etc/microshift/config.yaml
sudo sed -i "s/#baseDomain: microshift.example.com/baseDomain: {{.BaseDomain}}/g" /etc/microshift/config.yaml

sudo systemctl start microshift
sudo systemctl enable microshift
touch /home/{{.SSHUser}}/cloud-init-complete
`

type cloudInitParams struct {
	PullSecretB64 string
	NodeName      string
	BaseDomain    string
	OCPVersion    string
	RHSMUser      string
	RHSMPassword  string
	SSHUser       string
}

func renderCloudInit(params cloudInitParams) (string, error) {
	tmpl, err := template.New("cloud-init").Parse(cloudInitTemplate)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, params); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// ────────────────────────────────────────────────────────────────────────────
//  AWS clients
// ────────────────────────────────────────────────────────────────────────────

type awsClients struct {
	ec2     *ec2.Client
	route53 *route53.Client
}

func newAWSClient(ctx context.Context, cfg *types.InstallConfig) (*awsClients, error) {
	awsCfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(cfg.Platform.AWS.Region),
	)
	if err != nil {
		return nil, fmt.Errorf("loading AWS config: %w", err)
	}
	return &awsClients{
		ec2:     ec2.NewFromConfig(awsCfg),
		route53: route53.NewFromConfig(awsCfg),
	}, nil
}

// ────────────────────────────────────────────────────────────────────────────
//  CREATE
// ────────────────────────────────────────────────────────────────────────────

func (p *awsPlatform) Create(ctx context.Context, cfg *types.InstallConfig, st *state.State) (*ClusterInfo, error) {
	client, err := newAWSClient(ctx, cfg)
	if err != nil {
		return nil, err
	}
	cid := cfg.Metadata.Name

	// 1. VPC
	vpcOut, err := client.ec2.CreateVpc(ctx, &awsec2.CreateVpcInput{
		CidrBlock: aws.String(cfg.Network.VPCCIDR),
		TagSpecifications: tagSpecs(cid, ec2types.ResourceTypeVpc, map[string]string{
			"Name":                         cid + "-vpc",
			"Cluster":                      cid,
			"kubernetes.io/cluster/" + cid: "owned",
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("create vpc: %w", err)
	}
	vpcID := aws.ToString(vpcOut.Vpc.VpcId)

	_, _ = client.ec2.ModifyVpcAttribute(ctx, &awsec2.ModifyVpcAttributeInput{
		VpcId:              aws.String(vpcID),
		EnableDnsHostnames: &ec2types.AttributeBooleanValue{Value: aws.Bool(true)},
	})
	_, _ = client.ec2.ModifyVpcAttribute(ctx, &awsec2.ModifyVpcAttributeInput{
		VpcId:            aws.String(vpcID),
		EnableDnsSupport: &ec2types.AttributeBooleanValue{Value: aws.Bool(true)},
	})
	st.Add(state.Resource{Name: "vpc", Type: "aws_vpc", Provider: "aws", ID: vpcID})

	// 2. Internet Gateway
	igwOut, err := client.ec2.CreateInternetGateway(ctx, &awsec2.CreateInternetGatewayInput{
		TagSpecifications: tagSpecs(cid, ec2types.ResourceTypeInternetGateway, map[string]string{
			"Name": cid + "-internet-gateway",
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("create igw: %w", err)
	}
	igwID := aws.ToString(igwOut.InternetGateway.InternetGatewayId)
	_, err = client.ec2.AttachInternetGateway(ctx, &awsec2.AttachInternetGatewayInput{
		InternetGatewayId: aws.String(igwID),
		VpcId:             aws.String(vpcID),
	})
	if err != nil {
		return nil, fmt.Errorf("attach igw: %w", err)
	}
	st.Add(state.Resource{Name: "igw", Type: "aws_internet_gateway", Provider: "aws", ID: igwID})

	// 3. Public subnet
	azOut, err := client.ec2.DescribeAvailabilityZones(ctx, &awsec2.DescribeAvailabilityZonesInput{
		Filters: []ec2types.Filter{{Name: aws.String("state"), Values: []string{"available"}}},
	})
	if err != nil {
		return nil, fmt.Errorf("describe az: %w", err)
	}
	az := azOut.AvailabilityZones[0].ZoneName

	subOut, err := client.ec2.CreateSubnet(ctx, &awsec2.CreateSubnetInput{
		VpcId:            aws.String(vpcID),
		CidrBlock:        aws.String(cfg.Network.PublicSubnetCIDR),
		AvailabilityZone: az,
		TagSpecifications: tagSpecs(cid, ec2types.ResourceTypeSubnet, map[string]string{
			"Name": cid + "-public-subnet",
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("create subnet: %w", err)
	}
	subnetID := aws.ToString(subOut.Subnet.SubnetId)
	_, _ = client.ec2.ModifySubnetAttribute(ctx, &awsec2.ModifySubnetAttributeInput{
		SubnetId:            aws.String(subnetID),
		MapPublicIpOnLaunch: &ec2types.AttributeBooleanValue{Value: aws.Bool(true)},
	})
	st.Add(state.Resource{Name: "subnet", Type: "aws_subnet", Provider: "aws", ID: subnetID})

	// 4. Route table + route
	rtOut, err := client.ec2.CreateRouteTable(ctx, &awsec2.CreateRouteTableInput{
		VpcId: aws.String(vpcID),
		TagSpecifications: tagSpecs(cid, ec2types.ResourceTypeRouteTable, map[string]string{
			"Name": cid + "-public-route-table",
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("create route table: %w", err)
	}
	rtID := aws.ToString(rtOut.RouteTable.RouteTableId)

	_, err = client.ec2.CreateRoute(ctx, &awsec2.CreateRouteInput{
		RouteTableId:         aws.String(rtID),
		DestinationCidrBlock: aws.String("0.0.0.0/0"),
		GatewayId:            aws.String(igwID),
	})
	if err != nil {
		return nil, fmt.Errorf("create route: %w", err)
	}
	_, err = client.ec2.AssociateRouteTable(ctx, &awsec2.AssociateRouteTableInput{
		RouteTableId: aws.String(rtID),
		SubnetId:     aws.String(subnetID),
	})
	if err != nil {
		return nil, fmt.Errorf("associate route table: %w", err)
	}
	st.Add(state.Resource{Name: "route_table", Type: "aws_route_table", Provider: "aws", ID: rtID})

	// 5. Security Group
	sgOut, err := client.ec2.CreateSecurityGroup(ctx, &awsec2.CreateSecurityGroupInput{
		GroupName:   aws.String(cid + "-sg"),
		Description: aws.String("MicroShift cluster security group"),
		VpcId:       aws.String(vpcID),
		TagSpecifications: tagSpecs(cid, ec2types.ResourceTypeSecurityGroup, map[string]string{
			"Name": cid + "-sg",
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("create sg: %w", err)
	}
	sgID := aws.ToString(sgOut.GroupId)
	st.Add(state.Resource{Name: "sg", Type: "aws_security_group", Provider: "aws", ID: sgID})

	// Ingress rules
	ingressPorts := []int32{22, 6443}
	for _, port := range ingressPorts {
		_, err = client.ec2.AuthorizeSecurityGroupIngress(ctx, &awsec2.AuthorizeSecurityGroupIngressInput{
			GroupId: aws.String(sgID),
			IpPermissions: []ec2types.IpPermission{{
				FromPort:   aws.Int32(port),
				ToPort:     aws.Int32(port),
				IpProtocol: aws.String("tcp"),
				IpRanges:   []ec2types.IpRange{{CidrIp: aws.String("0.0.0.0/0")}},
			}},
		})
		if err != nil {
			return nil, fmt.Errorf("authorize ingress %d: %w", port, err)
		}
	}
	// All egress
	_, err = client.ec2.AuthorizeSecurityGroupEgress(ctx, &awsec2.AuthorizeSecurityGroupEgressInput{
		GroupId: aws.String(sgID),
		IpPermissions: []ec2types.IpPermission{{
			IpProtocol: aws.String("-1"),
			IpRanges:   []ec2types.IpRange{{CidrIp: aws.String("0.0.0.0/0")}},
		}},
	})
	if err != nil {
		return nil, fmt.Errorf("authorize egress: %w", err)
	}

	// 6. Key Pair
	sshKeyData, err := readSSHKey(cfg.SSHKey)
	if err != nil {
		return nil, err
	}
	kpName := cid + "_ssh_key"
	_, err = client.ec2.ImportKeyPair(ctx, &awsec2.ImportKeyPairInput{
		KeyName:           aws.String(kpName),
		PublicKeyMaterial: []byte(sshKeyData),
	})
	if err != nil {
		return nil, fmt.Errorf("import key pair: %w", err)
	}
	st.Add(state.Resource{Name: "key_pair", Type: "aws_key_pair", Provider: "aws", ID: kpName})

	// 7. EC2 Instance
	amiOut, err := client.ec2.DescribeImages(ctx, &awsec2.DescribeImagesInput{
		Owners: []string{"309956199498"},
		Filters: []ec2types.Filter{
			{Name: aws.String("architecture"), Values: []string{"x86_64"}},
			{Name: aws.String("root-device-type"), Values: []string{"ebs"}},
			{Name: aws.String("virtualization-type"), Values: []string{"hvm"}},
			{Name: aws.String("name"), Values: []string{"RHEL-9.2.0_HVM*"}},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("describe ami: %w", err)
	}
	if len(amiOut.Images) == 0 {
		return nil, fmt.Errorf("no matching RHEL AMI found")
	}
	amiID := aws.ToString(amiOut.Images[0].ImageId)

	userData, err := renderCloudInit(cloudInitParams{
		PullSecretB64: base64.StdEncoding.EncodeToString([]byte(cfg.PullSecret)),
		NodeName:      cid,
		BaseDomain:    cfg.BaseDomain,
		OCPVersion:    cfg.OCPVersion,
		RHSMUser:      cfg.RHSM.Username,
		RHSMPassword:  cfg.RHSM.Password,
		SSHUser:       "ec2-user",
	})
	if err != nil {
		return nil, fmt.Errorf("render cloud-init: %w", err)
	}

	runOut, err := client.ec2.RunInstances(ctx, &awsec2.RunInstancesInput{
		ImageId:          aws.String(amiID),
		InstanceType:     ec2types.InstanceType(cfg.Platform.AWS.InstanceType),
		MinCount:         aws.Int32(1),
		MaxCount:         aws.Int32(1),
		KeyName:          aws.String(kpName),
		SubnetId:         aws.String(subnetID),
		SecurityGroupIds: []string{sgID},
		UserData:         aws.String(base64.StdEncoding.EncodeToString([]byte(userData))),
		TagSpecifications: tagSpecs(cid, ec2types.ResourceTypeInstance, map[string]string{
			"Name": cid + "-microshift",
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("run instances: %w", err)
	}
	instID := aws.ToString(runOut.Instances[0].InstanceId)
	st.Add(state.Resource{Name: "microshift_node", Type: "aws_instance", Provider: "aws", ID: instID})

	// Wait for public IP
	publicIP, err := waitForPublicIP(ctx, client.ec2, instID)
	if err != nil {
		return nil, fmt.Errorf("waiting for public IP: %w", err)
	}

	// 8. Route53 DNS A record
	hzOut, err := client.route53.ListHostedZonesByName(ctx, &route53.ListHostedZonesByNameInput{
		DNSName: aws.String(cfg.BaseDomain + "."),
	})
	if err != nil {
		return nil, fmt.Errorf("list hosted zones: %w", err)
	}
	var zoneID string
	for _, z := range hzOut.HostedZones {
		if strings.TrimSuffix(aws.ToString(z.Name), ".") == cfg.BaseDomain {
			zoneID = strings.TrimPrefix(aws.ToString(z.Id), "/hostedzone/")
			break
		}
	}
	if zoneID == "" {
		return nil, fmt.Errorf("no Route53 hosted zone found for %s", cfg.BaseDomain)
	}

	fqdn := cid + "." + cfg.BaseDomain
	_, err = client.route53.ChangeResourceRecordSets(ctx, &route53.ChangeResourceRecordSetsInput{
		HostedZoneId: aws.String(zoneID),
		ChangeBatch: &r53types.ChangeBatch{
			Changes: []r53types.Change{{
				Action: r53types.ChangeActionUpsert,
				ResourceRecordSet: &r53types.ResourceRecordSet{
					Name: aws.String(fqdn),
					Type: r53types.RRTypeA,
					TTL:  aws.Int64(300),
					ResourceRecords: []r53types.ResourceRecord{
						{Value: aws.String(publicIP)},
					},
				},
			}},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create dns record: %w", err)
	}
	st.Add(state.Resource{Name: "dns_record", Type: "aws_route53_record", Provider: "aws", ID: fqdn})

	sshKeyPath := cfg.SSHPrivateKeyPath
	if sshKeyPath == "" {
		sshKeyPath = "~/.ssh/id_rsa"
	}
	return &ClusterInfo{
		NodePublicIP:  publicIP,
		SSHCommand:    fmt.Sprintf("ssh -i %s ec2-user@%s", sshKeyPath, publicIP),
		KubeconfigCmd: fmt.Sprintf("ssh -i %s ec2-user@%s sudo cat /var/lib/microshift/resources/kubeadmin/%s.%s/kubeconfig", sshKeyPath, publicIP, cid, cfg.BaseDomain),
		DNSFQDN:       fqdn,
	}, nil
}

// ────────────────────────────────────────────────────────────────────────────
//  DESTROY
// ────────────────────────────────────────────────────────────────────────────

func (p *awsPlatform) Destroy(ctx context.Context, st *state.State) error {
	cfg := &types.InstallConfig{
		CloudProvider: "aws",
		Platform: types.Platform{
			AWS: &types.AWSPlatform{Region: "us-east-2"},
		},
	}
	client, err := newAWSClient(ctx, cfg)
	if err != nil {
		return err
	}

	resources := st.All()
	for _, r := range resources {
		switch r.Type {
		case "aws_route53_record":
			parts := strings.SplitN(r.ID, ".", 2)
			if len(parts) < 2 {
				continue
			}
			hzOut, err := client.route53.ListHostedZonesByName(ctx, &route53.ListHostedZonesByNameInput{
				DNSName: aws.String(parts[1] + "."),
			})
			if err != nil {
				continue
			}
			var zoneID string
			for _, z := range hzOut.HostedZones {
				if strings.TrimSuffix(aws.ToString(z.Name), ".") == parts[1] {
					zoneID = strings.TrimPrefix(aws.ToString(z.Id), "/hostedzone/")
					break
				}
			}
			if zoneID != "" {
				_, _ = client.route53.ChangeResourceRecordSets(ctx, &route53.ChangeResourceRecordSetsInput{
					HostedZoneId: aws.String(zoneID),
					ChangeBatch: &r53types.ChangeBatch{
						Changes: []r53types.Change{{
							Action: r53types.ChangeActionDelete,
							ResourceRecordSet: &r53types.ResourceRecordSet{
								Name: aws.String(r.ID),
								Type: r53types.RRTypeA,
								TTL:  aws.Int64(300),
								ResourceRecords: []r53types.ResourceRecord{
									{Value: aws.String("0.0.0.0")},
								},
							},
						}},
					},
				})
			}

		case "aws_instance":
			_, _ = client.ec2.TerminateInstances(ctx, &awsec2.TerminateInstancesInput{
				InstanceIds: []string{r.ID},
			})

		case "aws_key_pair":
			_, _ = client.ec2.DeleteKeyPair(ctx, &awsec2.DeleteKeyPairInput{
				KeyName: aws.String(r.ID),
			})

		case "aws_security_group":
			_, _ = client.ec2.DeleteSecurityGroup(ctx, &awsec2.DeleteSecurityGroupInput{
				GroupId: aws.String(r.ID),
			})

		case "aws_route_table":
			desc, _ := client.ec2.DescribeRouteTables(ctx, &awsec2.DescribeRouteTablesInput{
				RouteTableIds: []string{r.ID},
			})
			if len(desc.RouteTables) > 0 {
				for _, assoc := range desc.RouteTables[0].Associations {
					if assoc.Main != nil && *assoc.Main {
						continue
					}
					_, _ = client.ec2.DisassociateRouteTable(ctx, &awsec2.DisassociateRouteTableInput{
						AssociationId: assoc.RouteTableAssociationId,
					})
				}
			}
			_, _ = client.ec2.DeleteRouteTable(ctx, &awsec2.DeleteRouteTableInput{
				RouteTableId: aws.String(r.ID),
			})

		case "aws_subnet":
			_, _ = client.ec2.DeleteSubnet(ctx, &awsec2.DeleteSubnetInput{
				SubnetId: aws.String(r.ID),
			})

		case "aws_internet_gateway":
			vpcRes := st.Get("vpc")
			if vpcRes != nil {
				_, _ = client.ec2.DetachInternetGateway(ctx, &awsec2.DetachInternetGatewayInput{
					InternetGatewayId: aws.String(r.ID),
					VpcId:             aws.String(vpcRes.ID),
				})
			}
			_, _ = client.ec2.DeleteInternetGateway(ctx, &awsec2.DeleteInternetGatewayInput{
				InternetGatewayId: aws.String(r.ID),
			})

		case "aws_vpc":
			_, _ = client.ec2.DeleteVpc(ctx, &awsec2.DeleteVpcInput{
				VpcId: aws.String(r.ID),
			})
		}
	}
	return nil
}

// ────────────────────────────────────────────────────────────────────────────
//  HELPERS
// ────────────────────────────────────────────────────────────────────────────

func tagSpecs(clusterID string, rt ec2types.ResourceType, extra map[string]string) []ec2types.TagSpecification {
	tags := make([]ec2types.Tag, 0, len(extra))
	for k, v := range extra {
		tags = append(tags, ec2types.Tag{Key: aws.String(k), Value: aws.String(v)})
	}
	return []ec2types.TagSpecification{{
		ResourceType: rt,
		Tags:         tags,
	}}
}

func readSSHKey(key string) (string, error) {
	if strings.HasPrefix(key, "ssh-") {
		return key, nil
	}
	data, err := os.ReadFile(key)
	if err != nil {
		return "", fmt.Errorf("read ssh key file %s: %w", key, err)
	}
	return strings.TrimSpace(string(data)), nil
}

func waitForPublicIP(ctx context.Context, client *ec2.Client, instanceID string) (string, error) {
	waiter := ec2.NewInstanceRunningWaiter(client)
	_, err := waiter.WaitForOutput(ctx, &awsec2.DescribeInstancesInput{
		InstanceIds: []string{instanceID},
	}, 5*60*1e9)
	if err != nil {
		return "", fmt.Errorf("waiting for instance running: %w", err)
	}
	desc, err := client.DescribeInstances(ctx, &awsec2.DescribeInstancesInput{
		InstanceIds: []string{instanceID},
	})
	if err != nil {
		return "", err
	}
	for _, r := range desc.Reservations {
		for _, inst := range r.Instances {
			if ip := aws.ToString(inst.PublicIpAddress); ip != "" {
				return ip, nil
			}
		}
	}
	return "", fmt.Errorf("instance %s has no public IP after startup", instanceID)
}
