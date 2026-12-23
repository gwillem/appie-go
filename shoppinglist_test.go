package appie

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestGetShoppingListItems(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}

		resp := graphQLResponse[json.RawMessage]{
			Data: json.RawMessage(`{
				"favoriteListV2": [{
					"id": "LIST-123",
					"description": "Boodschappen",
					"totalSize": 3,
					"items": [
						{"id": "item-1", "productId": 12345, "quantity": 2},
						{"id": "item-2", "productId": 67890, "quantity": 1},
						{"id": "item-3", "productId": 0, "quantity": 1}
					]
				}]
			}`),
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := New(WithBaseURL(srv.URL))
	items, err := client.GetShoppingListItems(context.Background(), "list-123")
	if err != nil {
		t.Fatal(err)
	}

	if len(items) != 3 {
		t.Fatalf("got %d items, want 3", len(items))
	}

	if items[0].ID != "item-1" {
		t.Errorf("got ID %q, want %q", items[0].ID, "item-1")
	}
	if items[0].ProductID != 12345 {
		t.Errorf("got ProductID %d, want 12345", items[0].ProductID)
	}
	if items[0].Quantity != 2 {
		t.Errorf("got Quantity %d, want 2", items[0].Quantity)
	}
	if items[2].ProductID != 0 {
		t.Errorf("got ProductID %d for free-text item, want 0", items[2].ProductID)
	}
}

func TestGetShoppingLists(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}

		var req struct {
			Variables struct {
				IDs []string `json:"ids"`
			} `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		// The API rejects a null ids argument; an empty array returns all lists.
		if req.Variables.IDs == nil || len(req.Variables.IDs) != 0 {
			t.Errorf("got ids %#v, want empty non-null array", req.Variables.IDs)
		}

		resp := graphQLResponse[json.RawMessage]{
			Data: json.RawMessage(`{
				"favoriteListV2": [
					{"id": "abc-123", "description": "Boodschappen", "totalSize": 5},
					{"id": "def-456", "description": "Weekmenu", "totalSize": 3}
				]
			}`),
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := New(WithBaseURL(srv.URL))
	lists, err := client.GetShoppingLists(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}

	if len(lists) != 2 {
		t.Fatalf("got %d lists, want 2", len(lists))
	}

	if lists[0].Name != "Boodschappen" {
		t.Errorf("got Name %q, want %q", lists[0].Name, "Boodschappen")
	}
	if lists[0].ItemCount != 5 {
		t.Errorf("got ItemCount %d, want 5", lists[0].ItemCount)
	}
	if lists[1].ID != "def-456" {
		t.Errorf("got ID %q, want %q", lists[1].ID, "def-456")
	}
}

// favoriteListServer serves one favorite list and records delete and order requests.
func favoriteListServer(t *testing.T, items string, deleted *[]string, ordered *map[int]int) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mobile-services/order/v1/items" {
			var req struct {
				Items []struct {
					ProductID int `json:"productId"`
					Quantity  int `json:"quantity"`
				} `json:"items"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			*ordered = map[int]int{}
			for _, item := range req.Items {
				(*ordered)[item.ProductID] = item.Quantity
			}
			return
		}

		var req struct {
			Query     string `json:"query"`
			Variables struct {
				ListID  string   `json:"favoriteListId"`
				ItemIDs []string `json:"itemIds"`
			} `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		data := `{"favoriteListV2": [{"id": "list-b", "items": ` + items + `}]}`
		if strings.Contains(req.Query, "favoriteListProductsDeleteV2") {
			if req.Variables.ListID != "LIST-B" {
				t.Errorf("deleted from list %q, want LIST-B", req.Variables.ListID)
			}
			*deleted = req.Variables.ItemIDs
			data = `{"favoriteListProductsDeleteV2": {"status": "SUCCESS"}}`
		}
		if err := json.NewEncoder(w).Encode(graphQLResponse[json.RawMessage]{Data: json.RawMessage(data)}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(srv.Close)
	return New(WithBaseURL(srv.URL))
}

const testListItems = `[
	{"id": "item-1", "productId": 123, "quantity": 2},
	{"id": "item-2", "productId": 0, "quantity": 1}
]`

func TestClearFavoriteList(t *testing.T) {
	var deleted []string
	client := favoriteListServer(t, testListItems, &deleted, nil)
	if err := client.ClearFavoriteList(context.Background(), "list-b"); err != nil {
		t.Fatal(err)
	}
	// Items without a product ID must be removed too.
	if want := []string{"item-1", "item-2"}; !slices.Equal(deleted, want) {
		t.Errorf("deleted %v, want %v", deleted, want)
	}
}

func TestClearFavoriteListEmpty(t *testing.T) {
	var deleted []string
	client := favoriteListServer(t, `[]`, &deleted, nil)
	if err := client.ClearFavoriteList(context.Background(), "list-b"); err != nil {
		t.Fatal(err)
	}
	if deleted != nil {
		t.Errorf("sent delete for empty list: %v", deleted)
	}
}

func TestClearFavoriteListWrongList(t *testing.T) {
	var deleted []string
	client := favoriteListServer(t, testListItems, &deleted, nil)
	for _, id := range []string{"", "list-a"} {
		if err := client.ClearFavoriteList(context.Background(), id); err == nil {
			t.Errorf("list %q: want error when the API returns another list", id)
		}
	}
	if deleted != nil {
		t.Errorf("deleted %v from another list", deleted)
	}
}

func TestFavoriteListToOrder(t *testing.T) {
	var ordered map[int]int
	client := favoriteListServer(t, testListItems, nil, &ordered)
	if err := client.FavoriteListToOrder(context.Background(), "list-b"); err != nil {
		t.Fatal(err)
	}
	if want := map[int]int{123: 2}; !maps.Equal(ordered, want) {
		t.Errorf("ordered %v, want %v", ordered, want)
	}
}
