package lme

func charField(bp int, name string, required bool) fieldSpec {
	return fieldSpec{BP: bp, Name: name, Type: typeChar, Required: required}
}

func stringField(bp int, name string, size int, required bool) fieldSpec {
	return fieldSpec{BP: bp, Name: name, Type: typeString, Size: size, Required: required}
}

func uint8Field(bp int, name string, required bool) fieldSpec {
	return fieldSpec{BP: bp, Name: name, Type: typeUInt8, Required: required}
}

func uint32Field(bp int, name string, required bool) fieldSpec {
	return fieldSpec{BP: bp, Name: name, Type: typeUInt32, Required: required}
}

func uint64Field(bp int, name string, required bool) fieldSpec {
	return fieldSpec{BP: bp, Name: name, Type: typeUInt64, Required: required}
}

func int32Field(bp int, name string, required bool) fieldSpec {
	return fieldSpec{BP: bp, Name: name, Type: typeInt32, Required: required}
}

func priceField(bp int, name string, required bool) fieldSpec {
	return fieldSpec{BP: bp, Name: name, Type: typePrice, Required: required}
}

func timestampField(bp int, name string, required bool) fieldSpec {
	return fieldSpec{BP: bp, Name: name, Type: typeTimestamp, Required: required}
}

var schemas = map[uint8]*schema{
	MsgHeartbeat: newSchema(
		stringField(0, "ReferenceTestRequestID", 21, false),
	),
	MsgTestRequest: newSchema(
		stringField(0, "TestRequestID", 21, true),
	),
	MsgResendRequest: newSchema(
		uint32Field(0, "StartSequence", true),
		uint32Field(1, "EndSequence", true),
	),
	MsgSequenceReset: newSchema(
		charField(0, "GapFill", false),
		uint32Field(1, "NewSequenceNumber", true),
	),
	MsgLogon: newSchema(
		stringField(0, "Password", 450, false),
		stringField(1, "NewPassword", 450, false),
		uint32Field(2, "NextExpectedMsgSeqNum", true),
		uint8Field(3, "SessionStatus", false),
		uint32Field(4, "HeartbeatInterval", true),
	),
	MsgLogout: newSchema(
		uint8Field(0, "SessionStatus", false),
	),
	MsgNewOrder: newSchema(
		stringField(0, "ClientOrderID", 19, true),
		uint64Field(4, "SecurityID", true),
		timestampField(5, "TransactTime", true),
		uint8Field(6, "Side", true),
		int32Field(7, "OrderQuantity", true),
		uint8Field(8, "OrderType", true),
		priceField(9, "OrderPrice", true),
		uint8Field(10, "TimeInForce", true),
		charField(11, "OrderRestrictions", true),
		charField(12, "OrderCapacity", true),
		uint8Field(13, "AccountType", true),
		uint64Field(15, "ClientIDShortCode", false),
		stringField(16, "LegalEntityID", 41, false),
		stringField(17, "ProprietaryClientID", 41, false),
		stringField(18, "EnteringFirm", 4, false),
		stringField(19, "OriginationTrader", 41, true),
		stringField(20, "CustomerAccount", 31, false),
		stringField(21, "CorrespondentBroker", 4, false),
		charField(23, "MarketMaker", false),
		uint64Field(24, "DecisionMaker", false),
		uint64Field(25, "InvestmentDecisionWithinFirm", false),
		uint64Field(26, "ExecutionWithinFirm", true),
		stringField(27, "InvestmentDecisionCountry", 3, false),
		stringField(28, "ExecutionDecisionCountry", 3, false),
		stringField(29, "ClientBranchCountry", 3, false),
		stringField(30, "BrokerClientID", 17, true),
		stringField(31, "Text", 51, false),
		fieldSpec{BP: 32, Name: "SelfMatchPreventionID", Type: typeUInt32},
		fieldSpec{BP: 33, Name: "DisplayQuantity", Type: typeUInt32},
		fieldSpec{BP: 34, Name: "ExpiryDate", Type: typeUInt32},
		priceField(35, "TriggerPrice", false),
		uint8Field(36, "TriggerPriceType", false),
		uint8Field(37, "TriggerType", false),
		priceField(38, "TriggerNewPrice", false),
		charField(40, "CancelOnDisconnect", false),
		charField(41, "DirectElectronicAccess", false),
		charField(42, "AggregatedOrder", false),
		charField(43, "PendingAllocationOrder", false),
		charField(44, "LiquidityProvisionOrder", false),
		charField(45, "RiskReductionOrder", false),
	),
	MsgAmendOrder: newSchema(
		stringField(0, "ClientOrderID", 19, true),
		uint64Field(2, "OrderID", false),
		stringField(3, "OriginalClientOrderID", 19, true),
		uint64Field(4, "SecurityID", true),
		timestampField(5, "TransactTime", true),
		uint8Field(6, "Side", true),
		int32Field(7, "OrderQuantity", true),
		uint8Field(8, "OrderType", true),
		priceField(9, "OrderPrice", true),
		uint8Field(10, "TimeInForce", true),
		charField(11, "OrderRestrictions", true),
		charField(12, "OrderCapacity", true),
		uint8Field(13, "AccountType", true),
		uint64Field(15, "ClientIDShortCode", false),
		stringField(16, "LegalEntityID", 41, false),
		stringField(17, "ProprietaryClientID", 41, false),
		stringField(18, "EnteringFirm", 4, false),
		stringField(19, "OriginationTrader", 41, true),
		stringField(20, "CustomerAccount", 31, false),
		stringField(21, "CorrespondentBroker", 4, false),
		charField(23, "MarketMaker", false),
		uint64Field(24, "DecisionMaker", false),
		uint64Field(25, "InvestmentDecisionWithinFirm", false),
		uint64Field(26, "ExecutionWithinFirm", true),
		stringField(27, "InvestmentDecisionCountry", 3, false),
		stringField(28, "ExecutionDecisionCountry", 3, false),
		stringField(29, "ClientBranchCountry", 3, false),
		stringField(30, "BrokerClientID", 17, true),
		stringField(31, "Text", 51, false),
		fieldSpec{BP: 33, Name: "DisplayQuantity", Type: typeUInt32},
		fieldSpec{BP: 34, Name: "ExpiryDate", Type: typeUInt32},
		priceField(35, "TriggerPrice", false),
		uint8Field(36, "TriggerPriceType", false),
		uint8Field(37, "TriggerType", false),
		priceField(38, "TriggerNewPrice", false),
		charField(40, "CancelOnDisconnect", false),
		charField(41, "DirectElectronicAccess", false),
		charField(42, "AggregatedOrder", false),
		charField(43, "PendingAllocationOrder", false),
		charField(44, "LiquidityProvisionOrder", false),
		charField(45, "RiskReductionOrder", false),
	),
	MsgCancelOrder: newSchema(
		stringField(0, "ClientOrderID", 19, true),
		uint64Field(2, "OrderID", false),
		stringField(3, "OriginalClientOrderID", 19, true),
		uint64Field(4, "SecurityID", true),
		timestampField(5, "TransactTime", true),
		uint8Field(6, "Side", true),
	),
	MsgMassQuote: newSchema(
		stringField(0, "QuoteID", 19, true),
		timestampField(1, "TransactTime", true),
		uint8Field(2, "AccountType", true),
		charField(3, "OrderRestrictions", true),
		charField(4, "OrderCapacity", true),
		uint64Field(6, "ClientIDShortCode", false),
		stringField(7, "LegalEntityID", 41, false),
		stringField(8, "ProprietaryClientID", 41, false),
		stringField(9, "EnteringFirm", 4, false),
		stringField(10, "OriginationTrader", 41, true),
		stringField(11, "CustomerAccount", 31, false),
		stringField(12, "CorrespondentBroker", 4, false),
		charField(14, "MarketMaker", false),
		uint64Field(15, "DecisionMaker", false),
		uint64Field(16, "InvestmentDecisionWithinFirm", false),
		uint64Field(17, "ExecutionDecisionWithinFirm", true),
		stringField(18, "InvestmentDecisionCountry", 3, false),
		stringField(19, "ExecutionDecisionCountry", 3, false),
		stringField(20, "ClientBranchCountry", 3, false),
		stringField(21, "BrokerClientID", 17, true),
		fieldSpec{BP: 22, Name: "SelfMatchPreventionID", Type: typeUInt32},
		charField(23, "DirectElectronicAccess", false),
		uint8Field(24, "TotalQuoteEntries", true),
		fieldSpec{BP: 25, Name: "QuoteSets", Type: typeQuoteSets, Required: true},
	),
}
