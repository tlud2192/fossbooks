import { createRouter, createWebHistory } from 'vue-router'
import Dashboard from '../views/Dashboard.vue'
import Reminders from '../views/Reminders.vue'
import Customers from '../views/Customers.vue'
import CustomerDetail from '../views/CustomerDetail.vue'
import Invoices from '../views/Invoices.vue'
import InvoiceForm from '../views/InvoiceForm.vue'
import Estimates from '../views/Estimates.vue'
import EstimateForm from '../views/EstimateForm.vue'
import TimeTracking from '../views/TimeTracking.vue'
import TaxCodes from '../views/TaxCodes.vue'
import Budgets from '../views/Budgets.vue'
import Recurring from '../views/Recurring.vue'
import Vendors from '../views/Vendors.vue'
import VendorDetail from '../views/VendorDetail.vue'
import PurchaseOrders from '../views/PurchaseOrders.vue'
import PurchaseOrderForm from '../views/PurchaseOrderForm.vue'
import Bills from '../views/Bills.vue'
import BillForm from '../views/BillForm.vue'
import BillPayments from '../views/BillPayments.vue'
import Expenses from '../views/Expenses.vue'
import Banking from '../views/Banking.vue'
import BankRegister from '../views/BankRegister.vue'
import Items from '../views/Items.vue'
import Inventory from '../views/Inventory.vue'
import Accounts from '../views/Accounts.vue'
import Reports from '../views/Reports.vue'
import Company from '../views/Company.vue'
import Payroll from '../views/Payroll.vue'
import BankFeeds from '../views/BankFeeds.vue'
import SalesReceipts from '../views/SalesReceipts.vue'
import CreditMemos from '../views/CreditMemos.vue'
import JournalEntries from '../views/JournalEntries.vue'
import ReceivePayments from '../views/ReceivePayments.vue'
import SalesTaxPayments from '../views/SalesTaxPayments.vue'
import VendorCredits from '../views/VendorCredits.vue'
import Login from '../views/Login.vue'
import Attachments from '../views/Attachments.vue'
import AuditLog from '../views/AuditLog.vue'
import Reconciliation from '../views/Reconciliation.vue'
import PayrollFilings from '../views/PayrollFilings.vue'
import { getToken } from '../auth'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: Dashboard, meta: { title: 'Home', icon: 'home', nav: '/' } },
    { path: '/reminders', component: Reminders, meta: { title: 'Reminders', icon: 'reminders', nav: '/reminders' } },
    { path: '/customers', component: Customers, meta: { title: 'Customers', icon: 'customers', nav: '/customers' } },
    { path: '/customers/:id', component: CustomerDetail, meta: { title: 'Customer Center', icon: 'customers', nav: '/customers' } },
    { path: '/invoices', component: Invoices, meta: { title: 'Invoices', icon: 'invoices', nav: '/invoices' } },
    { path: '/receive-payments', component: ReceivePayments, meta: { title: 'Receive Payments', icon: 'customers', nav: '/receive-payments' } },
    { path: '/invoices/new', component: InvoiceForm, meta: { title: 'New Invoice', icon: 'invoices', nav: '/invoices' } },
    { path: '/invoices/:id/edit', component: InvoiceForm, meta: { title: 'Edit Invoice', icon: 'invoices', nav: '/invoices' } },
    { path: '/estimates', component: Estimates, meta: { title: 'Estimates', icon: 'estimates', nav: '/estimates' } },
    { path: '/estimates/new', component: EstimateForm, meta: { title: 'New Estimate', icon: 'estimates', nav: '/estimates' } },
    { path: '/estimates/:id/edit', component: EstimateForm, meta: { title: 'Edit Estimate', icon: 'estimates', nav: '/estimates' } },
    { path: '/time-tracking', component: TimeTracking, meta: { title: 'Time Tracking', icon: 'time', nav: '/time-tracking' } },
    { path: '/tax-codes', component: TaxCodes, meta: { title: 'Sales Tax Codes', icon: 'tax', nav: '/tax-codes' } },
    { path: '/sales-tax-payments', component: SalesTaxPayments, meta: { title: 'Pay Sales Tax', icon: 'tax', nav: '/sales-tax-payments' } },
    { path: '/budgets', component: Budgets, meta: { title: 'Budgets', icon: 'budgets', nav: '/budgets' } },
    { path: '/recurring', component: Recurring, meta: { title: 'Recurring Transactions', icon: 'recurring', nav: '/recurring' } },
    { path: '/vendors', component: Vendors, meta: { title: 'Vendors', icon: 'vendors', nav: '/vendors' } },
    { path: '/vendors/:id', component: VendorDetail, meta: { title: 'Vendor Center', icon: 'vendors', nav: '/vendors' } },
    { path: '/purchase-orders', component: PurchaseOrders, meta: { title: 'Purchase Orders', icon: 'purchase-orders', nav: '/purchase-orders' } },
    { path: '/purchase-orders/new', component: PurchaseOrderForm, meta: { title: 'New Purchase Order', icon: 'purchase-orders', nav: '/purchase-orders' } },
    { path: '/purchase-orders/:id/edit', component: PurchaseOrderForm, meta: { title: 'Edit Purchase Order', icon: 'purchase-orders', nav: '/purchase-orders' } },
    { path: '/bills', component: Bills, meta: { title: 'Bills', icon: 'bills', nav: '/bills' } },
    { path: '/bills/new', component: BillForm, meta: { title: 'New Bill', icon: 'bills', nav: '/bills' } },
    { path: '/bills/:id/edit', component: BillForm, meta: { title: 'Edit Bill', icon: 'bills', nav: '/bills' } },
    { path: '/bill-payments', component: BillPayments, meta: { title: 'Pay Bills', icon: 'bills', nav: '/bills' } },
    { path: '/vendor-credits', component: VendorCredits, meta: { title: 'Vendor Credits', icon: 'bills', nav: '/vendor-credits' } },
    { path: '/expenses', component: Expenses, meta: { title: 'Expenses', icon: 'expenses', nav: '/expenses' } },
    { path: '/banking', component: Banking, meta: { title: 'Bank Accounts', icon: 'banking', nav: '/banking' } },
    { path: '/banking/:id', component: BankRegister, meta: { title: 'Bank Register', icon: 'banking', nav: '/banking' } },
    { path: '/items', component: Items, meta: { title: 'Item List', icon: 'items', nav: '/items' } },
    { path: '/inventory', component: Inventory, meta: { title: 'Inventory', icon: 'inventory', nav: '/inventory' } },
    { path: '/accounts', component: Accounts, meta: { title: 'Chart of Accounts', icon: 'accounts', nav: '/accounts' } },
    { path: '/reports', component: Reports, meta: { title: 'Report Center', icon: 'reports', nav: '/reports' } },
    { path: '/company', component: Company, meta: { title: 'Company Information', icon: 'company', nav: '/company' } },
    { path: '/payroll', component: Payroll, meta: { title: 'Payroll', icon: 'payroll', nav: '/payroll' } },
    { path: '/bank-feeds', component: BankFeeds, meta: { title: 'Bank Feeds', icon: 'bank-feeds', nav: '/bank-feeds' } },
    { path: '/attachments', component: Attachments, meta: { title: 'Documents', icon: 'attachments', nav: '/attachments' } },
    { path: '/audit-log', component: AuditLog, meta: { title: 'Audit Log', icon: 'audit', nav: '/company' } },
    { path: '/reconciliation', component: Reconciliation, meta: { title: 'Bank Reconciliation', icon: 'reconciliation', nav: '/reconciliation' } },
    { path: '/payroll-filings', component: PayrollFilings, meta: { title: 'Payroll Filings', icon: 'payroll', nav: '/payroll' } },
    { path: '/sales-receipts', component: SalesReceipts, meta: { title: 'Sales Receipts', icon: 'sales-receipt', nav: '/sales-receipts' } },
    { path: '/credit-memos', component: CreditMemos, meta: { title: 'Credit Memos', icon: 'credit-memo', nav: '/credit-memos' } },
    { path: '/journal-entries', component: JournalEntries, meta: { title: 'Journal Entries', icon: 'journal', nav: '/journal-entries' } },
    { path: '/login', component: Login, meta: { title: 'Sign In', icon: 'users', public: true } },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

router.beforeEach((to) => {
  if (to.meta.public) {
    return getToken() ? { path: '/' } : true
  }
  if (!getToken()) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  return true
})

export default router
