import {Routes} from "@angular/router";
import {SpendingComponent} from "@modules/dashboard/spending/pages/spending.component";

export const routes: Routes = [
  {
    path: '',
    component: SpendingComponent,
  },
  {
    path: 'categories',
    loadComponent: () => import('./pages/spending-categories.component').then(m => m.SpendingCategoriesComponent),
  },
];
