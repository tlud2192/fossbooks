# Workflows

These are the main QuickBooks Desktop-style workflows supported by the app. Each screen keeps the familiar list/toolbar/dialog pattern and uses the same underlying API as every other module.

## Customers and sales

1. Add a customer in **Customers**, then create an invoice from **Invoices** or the customer center.
2. Invoices support line items, tax codes, status, and live balance (`total - amount_paid`).
3. **Receive Payments** records one payment against one or more open invoices for a customer. Enter the payment amount, allocate it across invoices, and save. Voiding or deleting a payment restores every invoice balance. The legacy single-invoice **Receive Payment** dialog on the customer center still works.
4. **Sales Receipts** record immediate sales and post a linked bank deposit.
5. **Credit Memos** create a customer credit and can be applied to an invoice. Deleting a memo reverses its applications.
6. **Estimates** can be converted to invoices; **Time Tracking** can turn tracked time into an invoice.

## Vendors and purchases

1. Create purchase orders and receive items into inventory.
2. Enter bills and pay them from **Bill Payments**, or create **Vendor Credits** and apply them to bills.
3. **Expenses** record general spending with an expense account.
4. **Write Checks** and **New Transfer** in the bank register handle check numbers and two-sided transfers.

## Banking

- Bank accounts show opening balance, current balance, and a register of deposits, checks, transfers, and adjustments.
- Bank feeds stage OFX or CSV rows; staged rows can be added to the register, matched to an existing transaction, or ignored. Duplicate external IDs are detected.
- Reconciliation marks bank transactions as cleared and records a reconciliation summary.

## Inventory and COGS

- Product items can track inventory, cost, quantity on hand, and reorder points.
- Receiving a PO increases stock. Invoice and sales-receipt lines for tracked products decrease stock and post COGS as a balanced journal entry (debit `5000 Cost of Goods Sold`, credit inventory).
- Inventory adjustments and the valuation/transaction views show history and current value.

## Sales tax

- Tax codes store decimal rates (for example `0.0825`) and can be applied to invoices, sales receipts, and credit memos.
- **Pay Sales Tax** records a payment by tax code and can write a check against `2100 Sales Tax Payable`.
- The **Sales Tax Liability** report shows taxable amount, tax amount, payments, and net liability for the selected period.

## Payroll

- Employees, paychecks, and configurable withholding rates support a payroll-like workflow.
- Paychecks can be generated from approved time entries; deleting such a check marks the time entries unused again.
- Payroll filings and tax/summary reports roll up the results.

## Reports and company setup

- The Report Center covers financial statements, aging, sales/purchases analysis, budgets, cash flow, sales tax, and payroll.
- Company setup includes the chart of accounts, users and roles, preferences, reminders, attachments, and an audit log of changes.
