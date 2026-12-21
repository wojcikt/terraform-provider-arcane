package backup_s3_destination

import (
	"context"
	"fmt"

	"github.com/wojcikt/terraform-provider-arcane/internal/client"
	"github.com/wojcikt/terraform-provider-arcane/internal/provider/shared"
)

func findByName(ctx context.Context, api *client.ClientWithResponses, name string) (client.S3Destination, error) {
	var match client.S3Destination
	var start int64
	limit := int64(100)
	sort := "name"
	for {
		params := &client.ListS3DestinationsParams{Search: &name, Sort: &sort, Start: &start, Limit: &limit}
		result, err := api.ListS3DestinationsWithResponse(ctx, params)
		if err = shared.CheckAPIResponse("list S3 destinations", result, err); err != nil {
			return match, err
		}
		if result.JSON200 == nil || !result.JSON200.Success {
			return match, fmt.Errorf("the Arcane API did not return a successful S3 destination list")
		}
		items := result.JSON200.Data.GetOrEmpty()
		for _, item := range items {
			if item.Name == nil || *item.Name != name {
				continue
			}
			if item.Id == nil || *item.Id == "" {
				return match, fmt.Errorf("the Arcane API returned an S3 destination without an ID")
			}
			if match.Id != nil {
				return match, fmt.Errorf("multiple S3 destinations match name %q", name)
			}
			match = item
		}
		if !result.JSON200.Pagination.HasNextPage {
			break
		}
		if len(items) == 0 {
			return match, fmt.Errorf("the Arcane API returned an empty S3 destination page with more results")
		}
		start += int64(len(items))
	}
	if match.Id == nil {
		return match, fmt.Errorf("no S3 destination found with name %q", name)
	}
	return match, nil
}
