import { NavigatorScreenParams } from "@react-navigation/native";

export type AuthStackParamList = {
  SignIn: { email?: string } | undefined;
  SignUp: undefined;
  ForgotPassword: undefined;
  ResetPassword: { email: string };
};

export type TabParamList = {
  Home: undefined;
  Workouts: undefined;
  Profile: undefined;
};

export type RootStackParamList = {
  MainTabs: NavigatorScreenParams<TabParamList>;
  WorkoutForm: { workoutId?: string };
  WorkoutDetail: { workoutId: string };
  ExerciseSession: { exerciseId: string };
  ExecutionDetail: { executionId: string };
  BioimpedanceForm: { bioimpedanceId?: string };
  BioimpedanceHistory: undefined;
  Water: undefined;
  Profile: undefined;
  ChangePassword: undefined;
  WorkoutPlanning: undefined;
};

declare global {
  namespace ReactNavigation {
    interface RootParamList extends RootStackParamList {}
  }
}
