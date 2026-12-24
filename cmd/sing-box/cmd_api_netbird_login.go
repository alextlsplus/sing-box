package main

import (
	"context"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/daemon/vpnclient"

	"github.com/spf13/cobra"
)

func init() {
	v := &vpnCommand{
		domain:       commandAPINetBird.Name(),
		endpointType: C.TypeNetBird,
		authCommand:  "netbird login",
	}
	login := &cobra.Command{
		Use:   "login",
		Short: "Start or resume NetBird login and wait for authentication",
		Args:  cobra.NoArgs,
		RunE:  v.runAuth,
	}
	login.Flags().StringVarP(&v.endpointTag, "endpoint", "e", "", commandAPINetBirdEndpointUsage)
	login.Flags().BoolVar(&v.device, "device", false, "Log in with a device code on another device when supported")
	commandAPINetBird.AddCommand(login)
}

func (v *vpnCommand) loginNetBird(ctx context.Context, client daemon.StartedServiceClient, vpn vpnclient.Client) error {
	statusCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := client.SubscribeNetBirdStatus(statusCtx, &daemon.NetBirdStatusRequest{EndpointTag: v.endpointTag})
	if err != nil {
		return err
	}
	receive := func() (vpnAuthStatus, error) {
		endpoint, err := stream.Recv()
		if err != nil {
			return vpnAuthStatus{}, err
		}
		return newVPNAuthStatus(endpoint.Status, endpoint.Registered)
	}
	endpoint, err := receive()
	if err != nil {
		return err
	}
	if !endpoint.netBirdRegistered && endpoint.AuthChallenge == nil {
		cancel()
		_, err = client.NetBirdLogin(ctx, &daemon.NetBirdLoginRequest{EndpointTag: endpoint.EndpointTag})
		if err != nil {
			return err
		}
		// Read a fresh snapshot so a retry cannot report the previous login error.
		stream, err = client.SubscribeNetBirdStatus(ctx, &daemon.NetBirdStatusRequest{EndpointTag: endpoint.EndpointTag})
		if err != nil {
			return err
		}
		endpoint, err = receive()
		if err != nil {
			return err
		}
	}
	return v.authenticate(ctx, vpn, endpoint, receive)
}
