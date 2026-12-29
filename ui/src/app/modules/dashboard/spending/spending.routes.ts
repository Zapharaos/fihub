import {Routes} from "@angular/router";
import {CashFlowComponent} from "@modules/dashboard/spending/pages/cash-flow.component";

export const routes: Routes = [
  {
    path: '',
    component: CashFlowComponent,
  },
  {
    path: 'categories',
    loadComponent: () => import('./pages/spending-categories.component').then(m => m.SpendingCategoriesComponent),
  },
  {
    // a month (2026-12), a year (2026) or the last 12 months (last-12-months)
    path: ':period',
    loadComponent: () => import('./pages/spending.component').then(m => m.SpendingComponent),
  },
];
