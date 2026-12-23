package appie

import "time"

// token represents the authentication tokens returned by the API.
type token struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	MemberID     string `json:"member_id,omitempty"`
	ExpiresIn    int    `json:"expires_in"`
}

// config holds the client configuration stored in .appie.json.
type config struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	MemberID     string    `json:"member_id,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"`
	Site         string    `json:"site,omitempty"` // "nl" or "be", from WithSite
}

// NutritionalInfo represents a single nutrient value for a product.
type NutritionalInfo struct {
	// Name is the display name (e.g., "Fat", "Protein", "Energy").
	Name string `json:"name"`
	// Type is the nutrient identifier (e.g., "FAT", "PROTEIN", "ENERGY").
	Type string `json:"type"`
	// Value is the amount with unit (e.g., "15.5 g", "250 kcal").
	Value string `json:"value"`
}

// Product represents an AH product with pricing and availability information.
type Product struct {
	// ID is the webshop product ID used for ordering.
	ID int `json:"id"`
	// WebshopID is the string representation of the ID.
	WebshopID string `json:"webshopId,omitempty"`
	// Title is the product name.
	Title string `json:"title"`
	// Brand is the product brand (e.g., "AH Biologisch").
	Brand string `json:"brand,omitempty"`
	// Category is the main product category.
	Category string `json:"category,omitempty"`
	// SubCategory is the secondary product category.
	SubCategory string `json:"subCategory,omitempty"`
	// ShortDescription is a brief product description.
	ShortDescription string `json:"shortDescription,omitempty"`
	// Price contains current and previous pricing.
	Price Price `json:"price"`
	// Images contains product images in various sizes.
	Images []Image `json:"images,omitempty"`
	// NutriScore is the nutritional score (A-E).
	NutriScore string `json:"nutriScore,omitempty"`
	// NutritionalInfo contains detailed nutritional values for the product.
	NutritionalInfo []NutritionalInfo `json:"nutritionalInfo,omitempty"`
	// IsBonus indicates if the product is currently on promotion.
	IsBonus bool `json:"isBonus"`
	// BonusMechanism describes the type of bonus (e.g., "25% korting").
	BonusMechanism string `json:"bonusMechanism,omitempty"`
	// IsAvailable indicates if the product can be ordered online.
	IsAvailable bool `json:"isAvailable"`
	// IsOrderable indicates if the product can currently be ordered.
	IsOrderable bool `json:"isOrderable"`
	// IsPreviouslyBought indicates if the user has bought this before.
	IsPreviouslyBought bool `json:"isPreviouslyBought"`
	// UnitSize is the package size (e.g., "500 g", "1 L").
	UnitSize string `json:"unitSize,omitempty"`
	// UnitPriceDescription describes price per unit (e.g., "per kg €5.99").
	UnitPriceDescription string `json:"unitPriceDescription,omitempty"`
	// PropertyIcons contains icons like "vegan", "bio", etc.
	PropertyIcons []string `json:"propertyIcons,omitempty"`
	// BonusSegmentID is the promotion segment ID for bonus group entries.
	// Non-empty only for group-level bonus items (e.g., "Alle Hak*") that
	// have ID==0. Use GetBonusGroupProducts to resolve to individual products.
	BonusSegmentID string `json:"bonusSegmentId,omitempty"`
}

// Price represents product pricing in EUR.
type Price struct {
	// Now is the current price.
	Now float64 `json:"now"`
	// Was is the price before any discount (0 if no discount).
	Was float64 `json:"was,omitempty"`
	// UnitSize for price comparison purposes.
	UnitSize string `json:"unitSize,omitempty"`
}

// Image represents a product image. Images are available in multiple sizes
// (typically 48, 80, 200, 400, 800 pixels).
type Image struct {
	URL    string `json:"url"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}

// Order represents a shopping order (cart). Orders in AH can have various states:
// NEW, REOPENED, PROCESSING, DELIVERED, etc.
type Order struct {
	// ID is the numeric order ID.
	ID string `json:"id"`
	// Hash is used for order verification in API calls.
	Hash string `json:"hash,omitempty"`
	// State is the current order state (e.g., "NEW", "REOPENED").
	State string `json:"state,omitempty"`
	// Items contains all products in the order.
	Items []OrderItem `json:"items"`
	// TotalCount is the number of unique items.
	TotalCount int `json:"totalCount"`
	// TotalPrice is the total order value in EUR (after discounts).
	TotalPrice float64 `json:"totalPrice"`
	// TotalDiscount is the total bonus discount in EUR.
	TotalDiscount float64 `json:"totalDiscount,omitempty"`
	// LastUpdated is when the order was last modified.
	LastUpdated time.Time `json:"lastUpdated"`
}

// Subtotal returns the sum of undiscounted line prices (priceBeforeBonus * qty).
// Note: scratch card items may have no price, so Subtotal can be less than
// TotalPrice + TotalDiscount. Use TotalPrice for the actual amount to pay.
func (o *Order) Subtotal() float64 {
	var sum float64
	for _, item := range o.Items {
		if item.Product == nil {
			continue
		}
		unitPrice := item.Product.Price.Now
		if item.Product.Price.Was > 0 {
			unitPrice = item.Product.Price.Was
		}
		sum += float64(item.Quantity) * unitPrice
	}
	return sum
}

// OrderItem represents a product and quantity in an order.
type OrderItem struct {
	// ProductID is the webshop product ID.
	ProductID int `json:"productId"`
	// Quantity is the number of items (0 to remove).
	Quantity int `json:"quantity"`
	// Product contains product details when retrieved with the order.
	Product *Product `json:"product,omitempty"`
}

// OrderSummary provides totals and discount information for an order.
type OrderSummary struct {
	TotalItems    int     `json:"totalItems"`
	TotalPrice    float64 `json:"totalPrice"`
	TotalDiscount float64 `json:"totalDiscount,omitempty"`
	DeliveryCost  float64 `json:"deliveryCost,omitempty"`
}

// ShoppingList represents a user's shopping list. Users can have multiple lists.
type ShoppingList struct {
	// ID is a UUID identifying the list.
	ID string `json:"id"`
	// Name is the user-defined list name.
	Name string `json:"name,omitempty"`
	// ItemCount is the number of items in the list.
	ItemCount int `json:"itemCount,omitempty"`
	// Items contains the list items (may not always be populated).
	Items []ListItem `json:"items,omitempty"`
}

// ListItem represents an item in a shopping list. Items can be either
// linked to a product (by ProductID) or free-text entries (by Name).
type ListItem struct {
	// ID is the unique item identifier within the list.
	ID string `json:"id"`
	// Name is the item description (for free-text items).
	Name string `json:"name"`
	// ProductID links to a product (0 for free-text items).
	ProductID int `json:"productId,omitempty"`
	// Quantity is the desired amount.
	Quantity int `json:"quantity"`
	// Checked indicates if the item has been picked/crossed off.
	Checked bool `json:"checked"`
	// Product contains product details when available.
	Product *Product `json:"product,omitempty"`
}

// Member represents the member profile including address,
// loyalty cards, and customer segmentation data.
type Member struct {
	ID              string   `json:"id"`
	FirstName       string   `json:"firstName"`
	LastName        string   `json:"lastName"`
	Email           string   `json:"email"`
	Gender          string   `json:"gender,omitempty"`      // "MALE", "FEMALE", or empty
	DateOfBirth     string   `json:"dateOfBirth,omitempty"` // Format: "YYYY-MM-DD"
	PhoneNumber     string   `json:"phoneNumber,omitempty"` // Dutch format with country code
	Address         Address  `json:"address"`
	BonusCardNumber string   `json:"bonusCardNumber,omitempty"` // 13-digit card number
	GallCardNumber  string   `json:"gallCardNumber,omitempty"`  // Gall & Gall card
	Audiences       []string `json:"audiences,omitempty"`       // Customer segments
}

// Address represents a Dutch postal address.
type Address struct {
	Street           string `json:"street"`
	HouseNumber      int    `json:"houseNumber"`
	HouseNumberExtra string `json:"houseNumberExtra,omitempty"` // e.g., "A", "2-hoog"
	PostalCode       string `json:"postalCode"`                 // Dutch format: "1234AB"
	City             string `json:"city"`
	CountryCode      string `json:"countryCode,omitempty"` // e.g., "NL"
}

// Fulfillment represents a scheduled order with delivery information.
// A fulfillment is an order that has been submitted for delivery.
type Fulfillment struct {
	// OrderID is the numeric order identifier.
	OrderID int `json:"orderId"`
	// Status is the delivery status (e.g., "REOPENED", "SUBMITTED").
	Status string `json:"status"`
	// ShoppingType is the order type (e.g., "DELIVERY", "PICKUP").
	ShoppingType string `json:"shoppingType"`
	// TotalPrice is the order total in EUR.
	TotalPrice float64 `json:"totalPrice"`
	// TransactionCompleted indicates if the order has been paid/finalized.
	TransactionCompleted bool `json:"transactionCompleted"`
	// Modifiable is returned by AH, but stays true after the cut-off and even for
	// delivered orders. Use IsAfterCutOff instead.
	Modifiable bool `json:"modifiable"`
	// ClosingDateTime is the deadline for changing the order (UTC, RFC 3339).
	ClosingDateTime string `json:"closingDateTime,omitempty"`
	// IsAfterCutOff indicates that the order can no longer be changed.
	IsAfterCutOff bool `json:"isAfterCutOff"`
	// Reopenable indicates if the order can be reopened.
	Reopenable bool `json:"reopenable"`
	// IsSubscriptionOrder indicates if the order is part of a subscription.
	IsSubscriptionOrder bool `json:"isSubscriptionOrder"`
	// DeliveryMessage is the customer specified message for the delivery drivers.
	DeliveryMessage string `json:"deliveryMessage,omitempty"`
	// Delivery contains delivery slot and address information.
	Delivery FulfillmentDelivery `json:"delivery"`
}

// FulfillmentDelivery contains delivery details for a fulfillment.
type FulfillmentDelivery struct {
	// Status is the delivery status.
	Status string `json:"status"`
	// Method is the delivery method.
	Method string `json:"method"`
	// Slot contains the delivery time window.
	Slot DeliverySlot `json:"slot"`
	// Address is the delivery address.
	Address Address `json:"address"`
}

// DeliverySlot represents a delivery time window.
type DeliverySlot struct {
	// Date is the delivery date (YYYY-MM-DD).
	Date string `json:"date"`
	// DateDisplay is the formatted date (e.g., "dinsdag 20 januari").
	DateDisplay string `json:"dateDisplay"`
	// TimeDisplay is the formatted time window (e.g., "18:00 - 20:00").
	TimeDisplay string `json:"timeDisplay"`
	// StartTime is the slot start time (HH:MM).
	StartTime string `json:"startTime"`
	// EndTime is the slot end time (HH:MM).
	EndTime string `json:"endTime"`
}

// FulfillmentDetail represents a full order fulfillment with order lines.
// This is the detailed view returned by GetOrderHistory / GetOrderHistoryDetail.
type FulfillmentDetail struct {
	// OrderID is the numeric order identifier.
	OrderID int `json:"orderId"`
	// ClosingDateTime is the deadline for changing the order. It is also set for
	// open and cancelled orders.
	ClosingDateTime string `json:"closingDateTime,omitempty"`
	// Cancellable indicates if the order can still be cancelled.
	Cancellable bool `json:"cancellable"`
	// Reopenable indicates if the order can be reopened.
	Reopenable bool `json:"reopenable"`
	// PriceBeforeDiscount is the price of the products in EUR without discounts.
	PriceBeforeDiscount float64 `json:"priceBeforeDiscount"`
	// Discount is the total discount in EUR.
	Discount float64 `json:"discount"`
	// TotalPrice is the amount charged in EUR, after discounts and including other
	// costs. It can be 0 for open orders.
	TotalPrice float64 `json:"totalPrice"`
	// Delivery contains delivery details.
	// May be empty (no slot date) for cancelled orders.
	Delivery FulfillmentDelivery `json:"delivery"`
	// InvoiceID is the invoice reference. It is empty if the order was not delivered
	// or the invoice could not be retrieved.
	InvoiceID string `json:"invoiceId,omitempty"`
	// OrderLines contains the products in this order.
	OrderLines []OrderLine `json:"orderLines"`
}

// OrderLine represents a product line in a fulfilled order.
type OrderLine struct {
	// Quantity is the number ordered.
	Quantity int `json:"quantity"`
	// AllocatedQuantity is the actual quantity delivered (may differ from ordered).
	AllocatedQuantity int `json:"allocatedQuantity"`
	// Product contains the product details.
	Product *OrderLineProduct `json:"product,omitempty"`
}

// OrderLineProduct contains product details as returned in order fulfillment lines.
type OrderLineProduct struct {
	// ID is the webshop product ID.
	ID int `json:"id"`
	// Title is the product name.
	Title string `json:"title"`
	// Brand is the product brand.
	Brand string `json:"brand,omitempty"`
	// SalesUnitSize is the package size (e.g., "500 g").
	SalesUnitSize string `json:"salesUnitSize,omitempty"`
	// Category is the product category.
	Category string `json:"category,omitempty"`
	// ListPrice is the base price.
	ListPrice float64 `json:"listPrice"`
	// CurrentPrice is the unit price in today's catalog, which can differ from the
	// price paid. Discounts across items (e.g. "2e gratis") are
	// not included; see FulfillmentDetail.Discount.
	CurrentPrice float64 `json:"currentPrice"`
	// WasPrice is the previous price before discount (0 if none).
	WasPrice float64 `json:"wasPrice,omitempty"`
	// ImageURL is the product thumbnail URL.
	ImageURL string `json:"imageUrl,omitempty"`
}

// GraphQL request/response types

type graphQLRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type graphQLResponse[T any] struct {
	Data   T              `json:"data"`
	Errors []graphQLError `json:"errors,omitempty"`
}

type graphQLError struct {
	Message string `json:"message"`
	Path    []any  `json:"path,omitempty"`
}

// Receipt represents an in-store purchase receipt (kassabon).
type Receipt struct {
	// TransactionID uniquely identifies this receipt.
	TransactionID string `json:"transactionId"`
	// Date is the purchase date/time.
	Date string `json:"date"`
	// TotalAmount is the total purchase amount in EUR.
	TotalAmount float64 `json:"totalAmount"`
	// Items contains the purchased products (only in detailed receipt).
	Items []ReceiptItem `json:"items,omitempty"`
	// Discounts contains bonus/promotion discounts applied to the receipt.
	Discounts []ReceiptDiscount `json:"discounts,omitempty"`
	// Payments contains the payment methods used.
	Payments []ReceiptPayment `json:"payments,omitempty"`
}

// ReceiptItem represents a single item on a receipt.
type ReceiptItem struct {
	// Description is the product name/description.
	Description string `json:"description"`
	// Quantity is the number of items purchased.
	Quantity int `json:"quantity"`
	// Amount is the total price for this line item.
	Amount float64 `json:"amount"`
	// UnitPrice is the price per unit.
	UnitPrice float64 `json:"unitPrice,omitempty"`
	// ProductID is the POS-side product id printed on the kassabon
	// (PosReceiptProduct.id). It is NOT directly navigable on ah.nl;
	// see WebshopID for the webshop equivalent.
	ProductID int `json:"productId,omitempty"`
	// WebshopID is the AH webshop product id (the "wi<id>" used on
	// ah.nl), resolved from ProductID via productConvertId. The
	// in-memory zero value 0 means resolution failed or the API
	// returned its -1 sentinel; in JSON, 0 is omitted entirely
	// (omitempty), so consumers should treat "absent" as "unresolved".
	WebshopID int `json:"webshopId,omitempty"`
}

// ReceiptDiscount represents a discount line on a receipt (e.g. KRAS bonus).
type ReceiptDiscount struct {
	// Name is the discount description.
	Name string `json:"name"`
	// Amount is the discount amount (negative).
	Amount float64 `json:"amount"`
}

// ReceiptPayment represents a payment method used for a receipt.
type ReceiptPayment struct {
	// Method is the payment type (e.g. "PINNEN").
	Method string `json:"method"`
	// Amount is the amount paid.
	Amount float64 `json:"amount"`
}

// API error response
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *apiError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Code
}
