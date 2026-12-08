package httpapi

import (
	"carsharing/internal/catalog"
	"net/http"
)

func (h *handler) getModel(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	item, err := h.catalog.GetModel(r.Context(), currentActor(r), id)
	h.writeResult(w, r, http.StatusOK, item, err)
}

func (h *handler) createModel(w http.ResponseWriter, r *http.Request) {
	var input catalog.ModelInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	item, err := h.catalog.CreateModel(r.Context(), currentActor(r), input)
	h.writeResult(w, r, http.StatusCreated, item, err)
}

func (h *handler) updateModel(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var input catalog.ModelInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	item, err := h.catalog.UpdateModel(r.Context(), currentActor(r), id, input)
	h.writeResult(w, r, http.StatusOK, item, err)
}

func (h *handler) deleteModel(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	err := h.catalog.DeleteModel(r.Context(), currentActor(r), id)
	h.writeResult(w, r, http.StatusNoContent, nil, err)
}

func (h *handler) getCar(w http.ResponseWriter, r *http.Request) {
	vin, ok := h.pathVIN(w, r)
	if !ok {
		return
	}
	item, err := h.catalog.GetCar(r.Context(), currentActor(r), vin)
	h.writeResult(w, r, http.StatusOK, item, err)
}

func (h *handler) createCar(w http.ResponseWriter, r *http.Request) {
	var input catalog.NewCarInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	item, err := h.catalog.CreateCar(r.Context(), currentActor(r), input)
	h.writeResult(w, r, http.StatusCreated, item, err)
}

func (h *handler) updateCar(w http.ResponseWriter, r *http.Request) {
	vin, ok := h.pathVIN(w, r)
	if !ok {
		return
	}
	var input catalog.CarInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	item, err := h.catalog.UpdateCar(r.Context(), currentActor(r), vin, input)
	h.writeResult(w, r, http.StatusOK, item, err)
}

func (h *handler) deleteCar(w http.ResponseWriter, r *http.Request) {
	vin, ok := h.pathVIN(w, r)
	if !ok {
		return
	}
	err := h.catalog.DeleteCar(r.Context(), currentActor(r), vin)
	h.writeResult(w, r, http.StatusNoContent, nil, err)
}

func (h *handler) getCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	item, err := h.catalog.GetCategory(r.Context(), currentActor(r), id)
	h.writeResult(w, r, http.StatusOK, item, err)
}

func (h *handler) createCategory(w http.ResponseWriter, r *http.Request) {
	var input catalog.CategoryInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	item, err := h.catalog.CreateCategory(r.Context(), currentActor(r), input)
	h.writeResult(w, r, http.StatusCreated, item, err)
}

func (h *handler) updateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var input catalog.CategoryInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	item, err := h.catalog.UpdateCategory(r.Context(), currentActor(r), id, input)
	h.writeResult(w, r, http.StatusOK, item, err)
}

func (h *handler) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	err := h.catalog.DeleteCategory(r.Context(), currentActor(r), id)
	h.writeResult(w, r, http.StatusNoContent, nil, err)
}

func (h *handler) getPrice(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	item, err := h.catalog.GetPrice(r.Context(), currentActor(r), id)
	h.writeResult(w, r, http.StatusOK, item, err)
}

func (h *handler) createPrice(w http.ResponseWriter, r *http.Request) {
	var input catalog.NewPriceInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	item, err := h.catalog.CreatePrice(r.Context(), currentActor(r), input)
	h.writeResult(w, r, http.StatusCreated, item, err)
}

func (h *handler) updatePrice(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var input catalog.PriceInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	item, err := h.catalog.UpdatePrice(r.Context(), currentActor(r), id, input)
	h.writeResult(w, r, http.StatusOK, item, err)
}

func (h *handler) deletePrice(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	err := h.catalog.DeletePrice(r.Context(), currentActor(r), id)
	h.writeResult(w, r, http.StatusNoContent, nil, err)
}

func (h *handler) getZone(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	item, err := h.catalog.GetZone(r.Context(), currentActor(r), id)
	h.writeResult(w, r, http.StatusOK, item, err)
}

func (h *handler) createZone(w http.ResponseWriter, r *http.Request) {
	var input catalog.ZoneInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	item, err := h.catalog.CreateZone(r.Context(), currentActor(r), input)
	h.writeResult(w, r, http.StatusCreated, item, err)
}

func (h *handler) updateZone(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var input catalog.ZoneInput
	if !h.decodeJSON(w, r, &input) {
		return
	}
	item, err := h.catalog.UpdateZone(r.Context(), currentActor(r), id, input)
	h.writeResult(w, r, http.StatusOK, item, err)
}

func (h *handler) deleteZone(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	err := h.catalog.DeleteZone(r.Context(), currentActor(r), id)
	h.writeResult(w, r, http.StatusNoContent, nil, err)
}

func (h *handler) listModels(w http.ResponseWriter, r *http.Request) {
	query, ok := h.listQuery(w, r)
	if !ok {
		return
	}
	result, err := h.catalog.ListModels(r.Context(), currentActor(r), query)
	h.writeResult(w, r, http.StatusOK, result, err)
}

func (h *handler) listCars(w http.ResponseWriter, r *http.Request) {
	query, ok := h.listQuery(w, r, "status", "model_id", "tariff_category_id")
	if !ok {
		return
	}
	modelID, ok := h.idQuery(w, r, "model_id")
	if !ok {
		return
	}
	categoryID, ok := h.idQuery(w, r, "tariff_category_id")
	if !ok {
		return
	}
	result, err := h.catalog.ListCars(r.Context(), currentActor(r), catalog.CarFilter{Query: query, Status: r.URL.Query().Get("status"), ModelID: modelID, CategoryID: categoryID})
	h.writeResult(w, r, http.StatusOK, result, err)
}

func (h *handler) listPrices(w http.ResponseWriter, r *http.Request) {
	query, ok := h.listQuery(w, r, "tariff_category_id", "from", "to")
	if !ok {
		return
	}
	categoryID, ok := h.idQuery(w, r, "tariff_category_id")
	if !ok {
		return
	}
	from, ok := h.timeQuery(w, r, "from")
	if !ok {
		return
	}
	to, ok := h.timeQuery(w, r, "to")
	if !ok {
		return
	}
	result, err := h.catalog.ListPrices(r.Context(), currentActor(r), catalog.PriceFilter{Query: query, CategoryID: categoryID, From: from, To: to})
	h.writeResult(w, r, http.StatusOK, result, err)
}

func (h *handler) listCategories(w http.ResponseWriter, r *http.Request) {
	query, ok := h.listQuery(w, r, "is_active")
	if !ok {
		return
	}
	active, ok := h.boolQuery(w, r, "is_active")
	if !ok {
		return
	}
	result, err := h.catalog.ListCategories(r.Context(), currentActor(r), catalog.ActiveFilter{Query: query, IsActive: active})
	h.writeResult(w, r, http.StatusOK, result, err)
}

func (h *handler) listZones(w http.ResponseWriter, r *http.Request) {
	query, ok := h.listQuery(w, r, "is_active")
	if !ok {
		return
	}
	active, ok := h.boolQuery(w, r, "is_active")
	if !ok {
		return
	}
	result, err := h.catalog.ListZones(r.Context(), currentActor(r), catalog.ActiveFilter{Query: query, IsActive: active})
	h.writeResult(w, r, http.StatusOK, result, err)
}
